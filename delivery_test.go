//go:build cluster

package e2e

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// Имена одноразовых сервисов прогона: по префиксу их находит и убирает
// следующий прогон, если этот упал, не дойдя до уборки.
const disposablePrefix = "e2e-"

// Полный путь линии доставки на одноразовом сервисе-болванке (E2E-02):
// платформа заводит сервис вместе с репозиторием и заготовкой, CI заготовки
// публикует сборку, выкатка везёт её в кластер прогона, платформа сообщает о
// готовности процесса — и сервис удаляется вместе с репозиторием. Каждый шаг
// назван, чтобы падение говорило, где именно встала линия.
//
// Идёт только в организации-песочнице: сервис создаётся, и выкатка идёт в
// кластер прогона, который вместе со всем содержимым сносится в конце.
func TestFullDeliveryPath(t *testing.T) {
	ensurePreconditions(t)
	refuseUnlessRunCluster(t)
	sweepLeftovers(t)

	name := disposablePrefix + time.Now().UTC().Format("20060102-150405")
	product := anyProduct(t)

	// Создание — сага из четырёх шагов (регистрация, репозиторий, доступ CI,
	// продукт); отказ приходит с названием сорвавшегося шага в теле.
	var service Service
	err := platform.Post(contextFor(t, 3*time.Minute), "/services",
		map[string]string{"name": name, "product_id": product.ID}, &service)
	if err != nil {
		fail(t, "создание сервиса "+name+" с репозиторием", err)
	}
	t.Cleanup(func() { removeService(t, service) })
	if service.ID == "" || service.RepoURL == "" {
		t.Fatalf("сервис создан неполным: %+v", service)
	}
	t.Logf("сервис %s создан, репозиторий %s", service.Name, service.RepoURL)

	// Сборку публикует CI репозитория токеном, который платформа положила туда
	// сама (REPO-07): ждём чужой конвейер, обычно это несколько минут.
	var build Build
	waitUntil(t, "сборка из CI репозитория", 12*time.Minute, func() (bool, error) {
		var list BuildList
		if err := platform.Get(testContext(t), "/services/"+service.ID+"/builds?limit=1", &list); err != nil {
			return false, err
		}
		if len(list.Builds) == 0 {
			return false, nil
		}
		build = list.Builds[0]
		return true, nil
	})
	if build.Image == "" || build.CommitRevision == "" {
		t.Fatalf("сборка пришла неполной: %+v", build)
	}
	t.Logf("сборка %s: ветка %s, образ %s", build.ID, build.Branch, build.Image)

	var deployment Deployment
	err = platform.Post(contextFor(t, 3*time.Minute),
		"/services/"+service.ID+"/deployments",
		map[string]string{"build_id": build.ID}, &deployment)
	if err != nil {
		fail(t, "выкатка сборки", err)
	}
	t.Logf("выкачено в кластер %s, namespace %s", deployment.ClusterName, deployment.Namespace)

	statusPath := "/services/" + service.ID + "/status"
	var status WorkloadStatus
	waitUntil(t, "готовность процесса в кластере", 6*time.Minute, func() (bool, error) {
		if err := platform.Get(testContext(t), statusPath, &status); err != nil {
			return false, err
		}
		if !status.Deployed || len(status.Processes) == 0 {
			return false, nil
		}
		for _, process := range status.Processes {
			if process.ReadyReplicas < 1 {
				return false, nil
			}
		}
		return true, nil
	})
	for _, process := range status.Processes {
		t.Logf("процесс %s: образ %s, готово %d из %d", process.Name, process.Image, process.ReadyReplicas, process.DesiredReplicas)
	}

	// Выкатка сборки заводит версию сама (DEP-19) — это след, по которому
	// неразрушающий набор судит о линии доставки.
	page, err := platform.VersionsPage(testContext(t), service.ID, "")
	if err != nil {
		fail(t, "версии сервиса после выкатки", err)
	}
	found := false
	for _, version := range page.Versions {
		if version.CommitRevision == build.CommitRevision {
			found = true
			t.Logf("версия %d заведена выкаткой", version.Number)
		}
	}
	if !found {
		t.Fatalf("выкатка не оставила версии ревизии %s: %+v", build.CommitRevision, page.Versions)
	}
}

// Без продукта сервис не создаётся, а продукта «по умолчанию» у свежей
// организации нет — его заводит разовая подготовка.
func anyProduct(t *testing.T) Product {
	t.Helper()
	var list ProductList
	if err := platform.Get(testContext(t), "/organizations/current/products", &list); err != nil {
		fail(t, "перечень продуктов песочницы", err)
	}
	if len(list.Products) == 0 {
		t.Fatal("в песочнице нет ни одного продукта — сервис завести не в чем (hack/prepare-once.sh заводит продукт e2e)")
	}
	return list.Products[0]
}

// Организация размещается в старейшем кластере платформы автоматически.
// Кластер прогона обязан быть этим кластером: иначе болванка уедет в чужой
// кластер, а снять выкатку платформа не умеет.
func refuseUnlessRunCluster(t *testing.T) {
	t.Helper()
	expected := envOr("E2E_CLUSTER_NAME", "paas-e2e")
	clusters := listClusters(t)
	found := false
	for _, cluster := range clusters {
		if cluster.Name == expected {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("кластера прогона %s нет среди кластеров платформы — выкатывать некуда", expected)
	}
	oldest := clusters[0]
	for _, cluster := range clusters[1:] {
		if !cluster.CreatedAt.IsZero() && !oldest.CreatedAt.IsZero() &&
			cluster.CreatedAt.Time.Before(oldest.CreatedAt.Time) {
			oldest = cluster
		}
	}
	if oldest.Name != expected {
		t.Fatalf("организация размещается в старейшем кластере %s, а не в кластере прогона %s — выкатывать туда нельзя",
			oldest.Name, expected)
	}
}

// Следы прошлого прогона, упавшего до уборки: одноразовые сервисы по префиксу.
// Их нагрузка уже исчезла вместе с тем кластером; здесь убираем записи
// платформы и репозитории, чтобы следующий прогон начинался с чистого места.
func sweepLeftovers(t *testing.T) {
	t.Helper()
	var services []Service
	if err := platform.Get(testContext(t), "/services", &services); err != nil {
		fail(t, "перечень сервисов перед прогоном", err)
	}
	for _, service := range services {
		if !strings.HasPrefix(service.Name, disposablePrefix) {
			continue
		}
		t.Logf("убираем след прошлого прогона: сервис %s", service.Name)
		removeService(t, service)
	}
}

// Уборка — тоже проверяемый шаг: платформа удаляет сервис вместе с
// репозиторием (REPO-06), и после этого его не должно быть.
func removeService(t *testing.T, service Service) {
	t.Helper()
	path := "/services/" + service.ID
	if err := platform.Delete(contextFor(t, 2*time.Minute), path+"?with_repository=true"); err != nil {
		var refused *RefusedError
		if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
			return
		}
		t.Errorf("удаление сервиса %s вместе с репозиторием: %v", service.Name, err)
		return
	}
	err := platform.Get(testContext(t), path, new(Service))
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Status != http.StatusNotFound {
		t.Errorf("сервис %s после удаления всё ещё отвечает: %v", service.Name, err)
		return
	}
	t.Logf("сервис %s удалён вместе с репозиторием", service.Name)
}

// waitUntil опрашивает платформу, пока probe не скажет «готово». Сетевой сбой
// посреди ожидания не валит шаг сразу — линия доставки идёт минуты, и
// единичный провал не её вина; но на исходе срока называется последняя ошибка.
func waitUntil(t *testing.T, step string, limit time.Duration, probe func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(limit)
	var last error
	for {
		done, err := probe()
		if err == nil && done {
			return
		}
		last = err
		if time.Now().After(deadline) {
			if last != nil {
				fail(t, step+" (не дождались за "+limit.String()+")", last)
			}
			t.Fatalf("%s: не дождались за %s", step, limit)
		}
		time.Sleep(10 * time.Second)
	}
}

func init() {
	// Токен прогона — из секрета песочницы; вход paas-cli с машины владельца
	// сюда не подставляем: это его боевая организация.
	if os.Getenv("PAAS_API_TOKEN") == "" && os.Getenv("PAAS_SESSION_TOKEN") == "" {
		fmt.Fprintln(os.Stderr, "кластерный прогон идёт только в организации-песочнице: задайте PAAS_API_TOKEN её токеном")
		os.Exit(1)
	}
}
