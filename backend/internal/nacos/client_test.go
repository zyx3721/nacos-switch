package nacos

import (
	"testing"

	"nacos-switch-backend/internal/domain"
)

func TestVersionAndNamespaceNormalization(t *testing.T) {
	cases := []struct {
		version   string
		want      string
		namespace string
		wantNS    string
	}{
		{"1.x", "v1", "public", ""},
		{"2.x", "v2", "dev", "dev"},
		{"3.x", "v3", "", ""},
		{"3", "v3", "null", ""},
	}
	for _, item := range cases {
		client := New(domain.Environment{Version: item.version, Namespace: item.namespace}, 0)
		if got := client.version(); got != item.want {
			t.Fatalf("version %q => %q, want %q", item.version, got, item.want)
		}
		if got := client.namespace(); got != item.wantNS {
			t.Fatalf("namespace %q => %q, want %q", item.namespace, got, item.wantNS)
		}
	}
}

func TestParseServicePageV1(t *testing.T) {
	body := []byte(`{"count":1,"serviceList":[{"name":"svc-a","groupName":"DEFAULT_GROUP","ipCount":3}]}`)
	services, total, err := parseServicePage(body, false)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(services) != 1 || services[0].Name != "svc-a" || services[0].IPCount != 3 {
		t.Fatalf("unexpected result: %+v total=%d", services, total)
	}
}

func TestParseServicePageV3(t *testing.T) {
	body := []byte(`{"code":0,"data":{"totalCount":2,"pageItems":[{"name":"svc-a","ipCount":1},{"name":"svc-b","ipCount":2}]}}`)
	services, total, err := parseServicePage(body, true)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(services) != 2 || services[1].Name != "svc-b" {
		t.Fatalf("unexpected result: %+v total=%d", services, total)
	}
}

func TestParseInstancePageDefaults(t *testing.T) {
	body := []byte(`{"count":1,"list":[{"ip":"10.0.0.1","port":8080}]}`)
	instances, total, err := parseInstancePage(body)
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(instances) != 1 {
		t.Fatalf("unexpected counts: %d %d", total, len(instances))
	}
	instance := instances[0]
	if instance.Cluster != "DEFAULT" || instance.Weight != 1 || !instance.Enabled || instance.Healthy || instance.Ephemeral {
		t.Fatalf("unexpected defaults: %+v", instance)
	}
	if instance.Metadata == nil {
		t.Fatal("metadata should be initialized")
	}
}

func TestCheckResponse(t *testing.T) {
	client := New(domain.Environment{}, 0)
	if err := client.checkResponse(200, []byte(`{"code":0}`), "测试"); err != nil {
		t.Fatalf("code 0 should pass: %v", err)
	}
	if err := client.checkResponse(200, []byte(`{"code":500,"message":"boom"}`), "测试"); err == nil {
		t.Fatal("non-zero code should fail")
	}
	if err := client.checkResponse(500, []byte(`oops`), "测试"); err == nil {
		t.Fatal("HTTP 500 should fail")
	}
}