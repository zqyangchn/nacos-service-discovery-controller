package nacos_service_exporter

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"

	"nacos-service-discovery-controller/pkg/nacos"
)

func TestNamespaceScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []string
		want []string
	}{
		{"all", nil, []string{"", "a", "b", "c"}},
		{"single ID", []string{"a"}, []string{"a"}},
		{"multiple IDs", []string{" c", "public", "c"}, []string{"", "c"}},
		{"unknown ID", []string{"a", "missing"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var services, instances []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				id := r.URL.Query().Get("namespaceId")
				mu.Lock()
				defer mu.Unlock()
				switch r.URL.Path {
				case "/v1/auth/login":
					fmt.Fprint(w, `{"accessToken":"test","tokenTtl":3600}`)
				case "/v1/console/namespaces":
					fmt.Fprint(w, `{"data":[{"namespace":""},{"namespace":"a"},{"namespace":"b","namespaceShowName":"a"},{"namespace":"c"}]}`)
				case "/v1/ns/service/list":
					services = append(services, id)
					fmt.Fprint(w, `{"count":1,"doms":["demo"]}`)
				case "/v1/ns/instance/list":
					instances = append(instances, id)
					fmt.Fprint(w, `{"hosts":[{}]}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			endpoint, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.ParseUint(endpoint.Port(), 10, 16)
			if err != nil {
				t.Fatal(err)
			}
			cfg := nacos.NewConfig().SetScheme(endpoint.Scheme).SetIpAddr(endpoint.Hostname()).SetPort(port).SetNamespaceIDs(tc.ids)
			c, err := NewCollector(cfg)
			if err != nil {
				t.Fatal(err)
			}
			err = c.UpdateNamespace()
			if tc.want == nil {
				if err == nil || c.namespaceScrapesSuccess {
					t.Fatal("unknown namespace must fail without falling back to all")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := c.UpdateServices(); err != nil {
				t.Fatal(err)
			}
			if err := c.UpdateInstanceCount(); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			slices.Sort(services)
			slices.Sort(instances)
			if !slices.Equal(services, tc.want) || !slices.Equal(instances, tc.want) {
				t.Fatalf("service requests %q, instance requests %q, want %q", services, instances, tc.want)
			}
		})
	}
}

func TestEmptyNamespaceClearsInstanceCounts(t *testing.T) {
	c := &Collector{servicesFlattened: []Service{}, instancesCount: []InstanceCount{{Count: 1}}}
	if err := c.UpdateInstanceCount(); err != nil {
		t.Fatal(err)
	}
	if len(c.instancesCount) != 0 {
		t.Fatal("previous instances still reported after all services disappeared")
	}
}
