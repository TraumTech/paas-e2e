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

// Временные адреса, которые платформа выдала выкатке, должны отвечать
// снаружи: так проверяются DNS, сертификат и маршрут до процесса. Любой ответ
// годится — мы проверяем достижимость входа, а не поведение чужого сервиса.
func TestTemporaryHostsReachable(t *testing.T) {
	seen := map[string]bool{}
	for _, service := range listServices(t) {
		var status WorkloadStatus
		if err := platform.Get(testContext(t), "/services/"+service.ID+"/status", &status); err != nil {
			fail(t, "состояние сервиса "+service.Name, err)
			continue
		}
		for _, address := range status.Addresses {
			if !address.Temporary || address.Host == "" || seen[address.Host] {
				continue
			}
			seen[address.Host] = true

			t.Run(address.Host, func(t *testing.T) {
				code, err := platform.StatusOf(testContext(t), "https://"+address.Host+"/", false)
				if err != nil {
					fail(t, "хост "+address.Host, err)
				}
				t.Logf("сервис %s, ответ %d", service.Name, code)
			})
		}
	}

	if len(seen) == 0 {
		t.Skip("ни одного временного адреса")
	}
}

func listClusters(t *testing.T) []Cluster {
	t.Helper()
	var list ClusterList
	if err := platform.Get(testContext(t), "/v2/clusters", &list); err != nil {
		fail(t, "перечень кластеров", err)
	}
	if len(list.Clusters) == 0 {
		t.Fatal("платформа не отдала ни одного кластера")
	}
	return list.Clusters
}
