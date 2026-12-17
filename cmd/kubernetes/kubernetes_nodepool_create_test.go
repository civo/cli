package kubernetes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/civo/cli/common"
	"github.com/civo/cli/config"
)

func TestKubernetesNodePoolCreateShortName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/kubernetes/clusters":
			_, _ = w.Write([]byte(`{"page":1,"per_page":20,"pages":1,"items":[{"id":"11111111-2222-3333-4444-555555555555","name":"my-cluster"}]}`))
		case r.URL.Path == "/v2/kubernetes/clusters/11111111-2222-3333-4444-555555555555":
			_, _ = w.Write([]byte(`{"id":"11111111-2222-3333-4444-555555555555","name":"my-cluster"}`))
		case r.URL.Path == "/v2/kubernetes/clusters/11111111-2222-3333-4444-555555555555/pools":
			_, _ = w.Write([]byte(`{"id":"11111111-2222-3333-4444-555555555555","name":"my-cluster"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prevURL := config.Current.Meta.URL
	prevRegion := config.Current.Meta.DefaultRegion
	prevKeyName := config.Current.Meta.CurrentAPIKey
	prevKeys := config.Current.APIKeys
	prevPoolName := nodePoolName
	prevNumNodes := numTargetNodesPool
	prevSize := targetNodesPoolSize
	prevPublicIP := publicIpNodePool
	prevOutput := common.OutputFormat
	t.Cleanup(func() {
		config.Current.Meta.URL = prevURL
		config.Current.Meta.DefaultRegion = prevRegion
		config.Current.Meta.CurrentAPIKey = prevKeyName
		config.Current.APIKeys = prevKeys
		nodePoolName = prevPoolName
		numTargetNodesPool = prevNumNodes
		targetNodesPoolSize = prevSize
		publicIpNodePool = prevPublicIP
		common.OutputFormat = prevOutput
	})

	config.Current.Meta.URL = srv.URL
	config.Current.Meta.DefaultRegion = "LON1"
	config.Current.Meta.CurrentAPIKey = "test"
	config.Current.APIKeys = map[string]string{"test": "placeholder"}
	nodePoolName = "app"
	numTargetNodesPool = 1
	targetNodesPoolSize = "g4s.kube.small"
	publicIpNodePool = false
	common.OutputFormat = "json"

	kubernetesNodePoolCreateCmd.Run(kubernetesNodePoolCreateCmd, []string{"my-cluster"})
}

func TestKubernetesShowShortPoolIDAndHostname(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/kubernetes/clusters":
			_, _ = w.Write([]byte(`{"page":1,"per_page":20,"pages":1,"items":[{"id":"11111111-2222-3333-4444-555555555555","name":"my-cluster","firewall_id":"fw-1"}]}`))
		case "/v2/kubernetes/clusters/11111111-2222-3333-4444-555555555555":
			_, _ = w.Write([]byte(`{
				"id":"11111111-2222-3333-4444-555555555555",
				"name":"my-cluster",
				"firewall_id":"fw-1",
				"instances":[{"id":"inst-1","hostname":"node","public_ip":"1.2.3.4","status":"ACTIVE","size":"g4s.kube.small","cpu_cores":2,"ram_mb":4096,"disk_gb":20}],
				"pools":[{"id":"app","size":"g4s.kube.small","count":1,"instance_names":["node"]}]
			}`))
		case "/v2/firewalls":
			_, _ = w.Write([]byte(`[{"id":"fw-1","name":"default-fw"}]`))
		case "/v2/loadbalancers":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	prevURL := config.Current.Meta.URL
	prevRegion := config.Current.Meta.DefaultRegion
	prevKeyName := config.Current.Meta.CurrentAPIKey
	prevKeys := config.Current.APIKeys
	prevOutput := common.OutputFormat
	t.Cleanup(func() {
		config.Current.Meta.URL = prevURL
		config.Current.Meta.DefaultRegion = prevRegion
		config.Current.Meta.CurrentAPIKey = prevKeyName
		config.Current.APIKeys = prevKeys
		common.OutputFormat = prevOutput
	})

	config.Current.Meta.URL = srv.URL
	config.Current.Meta.DefaultRegion = "LON1"
	config.Current.Meta.CurrentAPIKey = "test"
	config.Current.APIKeys = map[string]string{"test": "placeholder"}
	common.OutputFormat = "human"

	kubernetesShowCmd.Run(kubernetesShowCmd, []string{"my-cluster"})
}
