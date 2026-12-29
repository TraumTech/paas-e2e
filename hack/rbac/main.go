// Команда rbac печатает роль кластера прогона с теми же правами, что
// платформа получает в кластерах stapel-infra (clusters/*/manifests/platform-*).
// Манифесты cluster-up.sh кладёт в cloud-init машины.
//
// Роль выдаётся пользователю paas-platform — под этим именем платформа
// предъявляется API-серверу эфемерного кластера (token-auth-file).
package main

import (
	"encoding/json"
	"fmt"
	"os"
)

const subject = "paas-platform"

type rule struct {
	APIGroups []string `json:"apiGroups"`
	Resources []string `json:"resources"`
	Verbs     []string `json:"verbs"`
}

var (
	readOnly = []string{"get", "list", "watch"}
	manage   = []string{"get", "list", "watch", "create", "update", "patch", "delete"}
)

// Права повторяют кластер платформы: без них выкатка и СУБД вроде бы
// проходят проверку, но падают глубже.
func rules() []rule {
	return []rule{
		{APIGroups: []string{""}, Resources: []string{"namespaces"}, Verbs: []string{"get", "list", "create", "patch", "delete"}},
		{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: manage},
		{APIGroups: []string{""}, Resources: []string{"services", "secrets", "configmaps", "serviceaccounts"}, Verbs: manage},
		{APIGroups: []string{"networking.k8s.io"}, Resources: []string{"ingresses"}, Verbs: manage},
		{APIGroups: []string{"gateway.networking.k8s.io"}, Resources: []string{"listenersets", "httproutes"}, Verbs: manage},
		{APIGroups: []string{"cert-manager.io"}, Resources: []string{"certificates"}, Verbs: manage},
		{APIGroups: []string{""}, Resources: []string{"pods", "events"}, Verbs: readOnly},
		{APIGroups: []string{""}, Resources: []string{"persistentvolumeclaims"}, Verbs: readOnly},
		{APIGroups: []string{""}, Resources: []string{"pods/log"}, Verbs: []string{"get"}},
		{APIGroups: []string{"postgresql.cnpg.io"}, Resources: []string{"clusters", "databases", "scheduledbackups"}, Verbs: manage},
		{APIGroups: []string{"seaweed.seaweedfs.com"}, Resources: []string{"seaweeds"}, Verbs: readOnly},
		{APIGroups: []string{"networking.k8s.io"}, Resources: []string{"networkpolicies"}, Verbs: manage},
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	meta := map[string]string{"name": subject}
	role := map[string]any{
		"apiVersion": "rbac.authorization.k8s.io/v1",
		"kind":       "ClusterRole",
		"metadata":   meta,
		"rules":      rules(),
	}
	binding := map[string]any{
		"apiVersion": "rbac.authorization.k8s.io/v1",
		"kind":       "ClusterRoleBinding",
		"metadata":   meta,
		"roleRef": map[string]string{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "ClusterRole",
			"name":     subject,
		},
		"subjects": []map[string]string{
			{"apiGroup": "rbac.authorization.k8s.io", "kind": "User", "name": subject},
		},
	}
	list := map[string]any{"apiVersion": "v1", "kind": "List", "items": []any{role, binding}}
	return json.NewEncoder(os.Stdout).Encode(list)
}
