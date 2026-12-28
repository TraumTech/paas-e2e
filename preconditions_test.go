//go:build cluster

package e2e

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
)

// Предусловия прогона: что платформа должна знать о песочнице и кластере
// прогона, чтобы сценарии имели смысл. Прогон обеспечивает их сам и каждый раз —
// сделанное узнаёт и пропускает, недостающее доводит; так нет дрейфа между
// «подготовили когда-то» и «что ожидают сценарии», а падение на предусловии
// называется в том же отчёте. Снаружи приходят только реквизиты: они нужны
// прогону для старта, а не порождаются им (README, «Реквизиты»).
type precondition struct {
	name   string
	ensure func() (string, error)
}

var (
	preconditionsOnce sync.Once
	preconditionsErr  error
)

func TestPreconditionsEnsured(t *testing.T) { ensurePreconditions(t) }

// ensurePreconditions доводит предусловия один раз на прогон: сценарии,
// которым они нужны, зовут её сами и не зависят от порядка запуска.
func ensurePreconditions(t *testing.T) {
	t.Helper()
	preconditionsOnce.Do(func() {
		for _, p := range preconditions() {
			state, err := p.ensure()
			if err != nil {
				preconditionsErr = fmt.Errorf("предусловие «%s»: %w", p.name, err)
				return
			}
			t.Logf("%s: %s", p.name, state)
		}
	})
	if preconditionsErr != nil {
		fail(t, "предусловия прогона", preconditionsErr)
	}
}

func preconditions() []precondition {
	clusterName := envOr("E2E_CLUSTER_NAME", "paas-e2e")
	zoneSlug := envOr("E2E_ZONE_SLUG", "e2e")
	host := clusterHost()

	return []precondition{
		{"подключение хостинга кода", func() (string, error) {
			var list ScmConnectionList
			if err := platform.Get(background(), "/v2/scm-connections", &list); err != nil {
				return "", err
			}
			if len(list.Connections) > 0 {
				c := list.Connections[0]
				return c.AccountType + " " + c.AccountLogin, nil
			}
			// Установить приложение в аккаунт песочницы без браузера нельзя —
			// это реквизит; завершить подключение по известной установке можно.
			installation := os.Getenv("E2E_GITHUB_INSTALLATION_ID")
			if installation == "" {
				return "", errors.New("подключения нет и не задан E2E_GITHUB_INSTALLATION_ID: установите GitHub App платформы в аккаунт песочницы и положите id установки в секрет")
			}
			var intent InstallIntent
			if err := platform.Post(background(), "/v2/scm-connections/install-intent", nil, &intent); err != nil {
				return "", err
			}
			u, err := url.Parse(intent.InstallURL)
			if err != nil || u.Query().Get("state") == "" {
				return "", fmt.Errorf("адрес установки без нонса: %q", intent.InstallURL)
			}
			var c ScmConnection
			body := map[string]string{"installation_id": installation, "state": u.Query().Get("state")}
			if err := platform.Post(background(), "/v2/scm-connections", body, &c); err != nil {
				return "", err
			}
			return "завершено: " + c.AccountType + " " + c.AccountLogin, nil
		}},

		{"кластер прогона " + clusterName, func() (string, error) {
			// Кластеры платформы заводит оператор (paas-workloads add-cluster),
			// владелец размещается в старейшем из них автоматически.
			if c := findCluster(clusterName); c != nil {
				return "есть (" + age(c.LastContactAt.Time) + ")", nil
			}
			return "", fmt.Errorf("кластера %s нет среди кластеров платформы: его заводит оператор командой paas-workloads add-cluster", clusterName)
		}},

		{"доменная зона " + zoneSlug + " с базовым хостом " + host, func() (string, error) {
			var list DomainZoneList
			if err := platform.Get(background(), "/v2/domain-zones", &list); err != nil {
				return "", err
			}
			var zone *DomainZone
			for i := range list.Zones {
				if list.Zones[i].Slug == zoneSlug {
					zone = &list.Zones[i]
				}
			}
			if zone == nil {
				body := map[string]string{"slug": zoneSlug, "name": "Кластер прогона"}
				if err := platform.Post(background(), "/v2/domain-zones", body, nil); err != nil {
					return "", err
				}
				zone = &DomainZone{Slug: zoneSlug}
			}
			if zone.BaseHost == host {
				return "есть", nil
			}
			path := "/v2/domain-zones/" + url.PathEscape(zoneSlug) + "/host"
			if err := platform.Put(background(), path, map[string]string{"base_host": host}, nil); err != nil {
				return "", err
			}
			return "задана", nil
		}},
	}
}

func findCluster(name string) *Cluster {
	var list ClusterList
	if err := platform.Get(background(), "/v2/clusters", &list); err != nil {
		return nil
	}
	for i := range list.Clusters {
		if list.Clusters[i].Name == name {
			return &list.Clusters[i]
		}
	}
	return nil
}
