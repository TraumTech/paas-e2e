//go:build cluster

package e2e

import (
	"testing"
)

// Кластер, с которым платформа потеряла связь, ломает выкатки молча: ручки
// отвечают, а катить некуда.
func TestClustersConnected(t *testing.T) {
	for _, cluster := range listClusters(t) {
		t.Run(cluster.Name, func(t *testing.T) {
			if !cluster.Connected() {
				t.Fatalf("платформа не имеет связи с кластером %s (последний контакт %s)",
					cluster.Name, age(cluster.LastContactAt.Time))
			}
			t.Logf("кластер %s, последний контакт %s", cluster.Name, age(cluster.LastContactAt.Time))
		})
	}
}

// Состояние выкаченного сервиса глазами платформы: если процесс выкачен, но
// готовых реплик нет — сервис лежит, даже когда API платформы бодр.
func TestDeployedWorkloadsHealthy(t *testing.T) {
	services := listServices(t)
	deployed := 0

	for _, service := range services {
		var status WorkloadStatus
		path := "/services/" + service.ID + "/status"
		if err := platform.Get(testContext(t), path, &status); err != nil {
			t.Run(service.Name, func(t *testing.T) {
				fail(t, "состояние сервиса "+service.Name, err)
			})
			continue
		}
		if !status.Deployed {
			continue
		}
		deployed++

		t.Run(service.Name, func(t *testing.T) {
			for _, process := range status.Processes {
				if process.ReadyReplicas < 1 {
					t.Errorf("процесс %s: готовых реплик %d из %d желаемых",
						process.Name, process.ReadyReplicas, process.DesiredReplicas)
				}
				// Завершённые экземпляры — след вытеснений с прерываемых узлов,
				// платформа отдаёт их вместе с живыми; здоровье определяют живые.
				finished := 0
				for _, pod := range process.Pods {
					if pod.Phase == "Succeeded" || pod.Phase == "Failed" {
						finished++
						continue
					}
					if !pod.Ready {
						t.Errorf("процесс %s, экземпляр %s: не готов (%s, %s %s)",
							process.Name, pod.Name, pod.Phase, pod.Reason, pod.Message)
					}
				}
				t.Logf("процесс %s: готово %d из %d, завершённых экземпляров %d",
					process.Name, process.ReadyReplicas, process.DesiredReplicas, finished)
			}
		})
	}

	if deployed == 0 {
		t.Fatal("ни один сервис не значится выкаченным")
	}
}

// Домены, которые платформа сгенерировала выкаткой, должны отвечать снаружи:
// так проверяются DNS, сертификат и маршрут до процесса. Любой ответ годится —
// мы проверяем достижимость входа, а не поведение чужого сервиса.
func TestDeclaredHostsReachable(t *testing.T) {
	var routes RouteList
	if err := platform.Get(testContext(t), "/v2/organizations/current/service-routes", &routes); err != nil {
		fail(t, "маршруты сервисов", err)
	}

	seen := map[string]bool{}
	for _, route := range routes.Declared {
		if route.Host == "" || seen[route.Host] {
			continue
		}
		seen[route.Host] = true

		t.Run(route.Host, func(t *testing.T) {
			status, err := platform.StatusOf(testContext(t), "https://"+route.Host+"/", false)
			if err != nil {
				fail(t, "хост "+route.Host, err)
			}
			t.Logf("сервис %s, ответ %d", route.ServiceName, status)
		})
	}

	if len(seen) == 0 {
		t.Skip("ни одного объявленного хоста")
	}
}

func listClusters(t *testing.T) []Cluster {
	t.Helper()
	var list ClusterList
	if err := platform.Get(testContext(t), "/v2/organizations/current/clusters", &list); err != nil {
		fail(t, "перечень кластеров", err)
	}
	if len(list.Clusters) == 0 {
		t.Fatal("платформа не отдала ни одного кластера")
	}
	return list.Clusters
}
