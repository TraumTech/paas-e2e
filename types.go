package e2e

import (
	"encoding/json"
	"strings"
	"time"
)

// Timestamp читает время из ответа API: protojson отдаёт пустую строку у
// незаполненного поля, а обычный time.Time на ней спотыкается.
type Timestamp struct{ time.Time }

func (t *Timestamp) UnmarshalJSON(data []byte) error {
	raw := strings.TrimSpace(string(data))
	if raw == "" || raw == "null" {
		t.Time = time.Time{}
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s == "" {
		t.Time = time.Time{}
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return err
	}
	t.Time = parsed
	return nil
}

type Organization struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Product struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Stage string `json:"stage"`
}

type ProductList struct {
	Products []Product `json:"products"`
}

type Service struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	RepoURL   string    `json:"repo_url"`
	Product   Product   `json:"product"`
	CreatedAt time.Time `json:"created_at"`
}

type Version struct {
	ID             string    `json:"id"`
	Number         int64     `json:"number"`
	Image          string    `json:"image"`
	Branch         string    `json:"branch"`
	CommitRevision string    `json:"commit_revision"`
	CreatedAt      time.Time `json:"created_at"`
}

// VersionPage — страница версий сервиса с курсором на следующую.
type VersionPage struct {
	Versions   []Version `json:"versions"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

type ProtocolRef struct {
	Name          string    `json:"name"`
	Format        string    `json:"format"`
	ServiceID     string    `json:"service_id"`
	VersionNumber int64     `json:"version_number"`
	PublishedAt   time.Time `json:"published_at"`
}

type ProtocolList struct {
	ServiceID string        `json:"service_id"`
	Protocols []ProtocolRef `json:"protocols"`
}

type Protocol struct {
	Name         string          `json:"name"`
	Format       string          `json:"format"`
	Published    bool            `json:"published"`
	DocumentText string          `json:"document_text"`
	Document     json.RawMessage `json:"document"`
	PublishedAt  time.Time       `json:"published_at"`
}

type Cluster struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	Topology      string    `json:"topology"`
	LastContactAt Timestamp `json:"last_contact_at"`
	CreatedAt     Timestamp `json:"created_at"`
}

// Connected — связь с кластером подтверждалась хотя бы раз.
func (c Cluster) Connected() bool { return !c.LastContactAt.IsZero() }

type ClusterList struct {
	Clusters []Cluster `json:"clusters"`
}

type Pod struct {
	Name     string `json:"name"`
	Phase    string `json:"phase"`
	Ready    bool   `json:"ready"`
	Restarts int64  `json:"restarts"`
	Reason   string `json:"reason"`
	Message  string `json:"message"`
}

type Process struct {
	Name            string `json:"name"`
	Image           string `json:"image"`
	DesiredReplicas int64  `json:"desired_replicas"`
	ReadyReplicas   int64  `json:"ready_replicas"`
	Pods            []Pod  `json:"pods"`
}

type WorkloadStatus struct {
	Deployed  bool      `json:"deployed"`
	Processes []Process `json:"processes"`
}

type ServiceRoute struct {
	ZoneSlug    string `json:"zone_slug"`
	Prefix      string `json:"prefix"`
	ServiceName string `json:"service_name"`
}

type DeclaredRoute struct {
	ZoneSlug    string `json:"zone_slug"`
	Host        string `json:"host"`
	Prefix      string `json:"prefix"`
	ServiceName string `json:"service_name"`
	ProcessName string `json:"process_name"`
}

type RouteList struct {
	Routes   []ServiceRoute  `json:"routes"`
	Declared []DeclaredRoute `json:"declared"`
}

type ConsumerCompatibility struct {
	ConsumerServiceName   string `json:"consumer_service_name"`
	ConsumerVersionNumber int64  `json:"consumer_version_number"`
	Breaking              bool   `json:"breaking"`
	Comparable            bool   `json:"comparable"`
}

type CompatibilityReport struct {
	Breaking  bool                    `json:"breaking"`
	Consumers []ConsumerCompatibility `json:"consumers"`
}

type Build struct {
	ID             string    `json:"id"`
	Branch         string    `json:"branch"`
	CommitRevision string    `json:"commit_revision"`
	Image          string    `json:"image"`
	HasContract    bool      `json:"has_contract"`
	CreatedAt      time.Time `json:"created_at"`
}

type BuildList struct {
	Builds []Build `json:"builds"`
}

type Deployment struct {
	ClusterName string `json:"cluster_name"`
	Namespace   string `json:"namespace"`
}

type ScmConnection struct {
	ID           string `json:"id"`
	Provider     string `json:"provider"`
	AccountLogin string `json:"account_login"`
	AccountType  string `json:"account_type"`
}

type ScmConnectionList struct {
	Connections []ScmConnection `json:"connections"`
}

type InstallIntent struct {
	InstallURL string `json:"install_url"`
}

type RegistryCredential struct {
	Server   string `json:"server"`
	Username string `json:"username"`
}

type RegistryCredentialList struct {
	Credentials []RegistryCredential `json:"credentials"`
}

type DomainZone struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	BaseHost string `json:"base_host"`
}

type DomainZoneList struct {
	Zones []DomainZone `json:"zones"`
}
