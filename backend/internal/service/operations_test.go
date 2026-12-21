package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"nacos-switch-backend/internal/domain"
	"nacos-switch-backend/internal/nacos"
	"nacos-switch-backend/internal/repository"
	"nacos-switch-backend/internal/security"
)

type fakeNacosAuthServer struct {
	server         *httptest.Server
	mu             sync.Mutex
	username       string
	password       string
	token          string
	instances      map[string][]nacos.Instance
	staleInstances map[string][]nacos.Instance
	staleRemaining map[string]int
	loginCount     int
}

func newFakeNacosAuthServer(t *testing.T, username, password string) *fakeNacosAuthServer {
	t.Helper()
	fake := &fakeNacosAuthServer{
		username:       username,
		password:       password,
		token:          "test-token",
		instances:      make(map[string][]nacos.Instance),
		staleInstances: make(map[string][]nacos.Instance),
		staleRemaining: make(map[string]int),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/nacos/v3/auth/user/login", fake.handleLogin)
	mux.HandleFunc("/nacos/v3/admin/ns/instance/list", fake.handleInstanceList)
	fake.server = httptest.NewServer(mux)
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeNacosAuthServer) setInstances(serviceName string, instances ...nacos.Instance) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.instances[serviceName] = append([]nacos.Instance(nil), instances...)
}

func (f *fakeNacosAuthServer) setDelayedInstances(serviceName string, staleCount int, stale, current []nacos.Instance) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.instances[serviceName] = append([]nacos.Instance(nil), current...)
	f.staleInstances[serviceName] = append([]nacos.Instance(nil), stale...)
	f.staleRemaining[serviceName] = staleCount
}

func (f *fakeNacosAuthServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	if r.PostForm.Get("username") != f.username || r.PostForm.Get("password") != f.password {
		writeFakeJSON(w, http.StatusForbidden, map[string]any{"code": 10001, "message": "access denied"})
		return
	}
	f.mu.Lock()
	f.loginCount++
	f.mu.Unlock()
	writeFakeJSON(w, http.StatusOK, map[string]any{"accessToken": f.token})
}

func (f *fakeNacosAuthServer) handleInstanceList(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("accessToken") != f.token {
		writeFakeJSON(w, http.StatusForbidden, map[string]any{"code": 10001, "message": "access denied"})
		return
	}
	serviceName := r.URL.Query().Get("serviceName")
	f.mu.Lock()
	var instances []nacos.Instance
	if f.staleRemaining[serviceName] > 0 {
		instances = append(instances, f.staleInstances[serviceName]...)
		f.staleRemaining[serviceName]--
	} else {
		instances = append(instances, f.instances[serviceName]...)
	}
	f.mu.Unlock()
	items := make([]map[string]any, 0, len(instances))
	for _, instance := range instances {
		items = append(items, map[string]any{
			"ip":          instance.IP,
			"port":        instance.Port,
			"clusterName": instance.Cluster,
			"weight":      instance.Weight,
			"metadata":    instance.Metadata,
			"enabled":     instance.Enabled,
			"healthy":     instance.Healthy,
			"ephemeral":   instance.Ephemeral,
		})
	}
	writeFakeJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "success", "data": items})
}

func writeFakeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func createEncryptedBatchEnvironment(t *testing.T, serverURL string, state domain.BatchPlanState) (int64, *repository.Store, *security.Cipher) {
	t.Helper()
	store, err := repository.Open(filepath.Join(t.TempDir(), "batch-auth.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	cipher, err := security.NewCipher("test-secret")
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	passwordCipher, err := cipher.Encrypt("secret")
	if err != nil {
		t.Fatalf("encrypt password: %v", err)
	}
	envID, err := store.CreateEnvironment(domain.Environment{
		Name: "demo", Version: "3.x", ServerURL: serverURL,
		Namespace: "public", Group: "DEFAULT_GROUP", Cluster: "DEFAULT",
		Username: "nacos", PasswordCipher: passwordCipher,
		Parallel: 8, Enabled: true,
		BatchPlan: domain.BatchPlan{
			"demo-web": [][]string{{"172.31.0.11:80", "172.31.0.12:80"}, {"172.31.0.13:80"}},
		},
		BatchPlanState: state,
	})
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	return envID, store, cipher
}

func TestDecryptEnvironmentRestoresPasswordAndToken(t *testing.T) {
	cipher, err := security.NewCipher("test-secret")
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	passwordCipher, err := cipher.Encrypt("pwd")
	if err != nil {
		t.Fatalf("encrypt password: %v", err)
	}
	tokenCipher, err := cipher.Encrypt("tok")
	if err != nil {
		t.Fatalf("encrypt token: %v", err)
	}
	env, err := DecryptEnvironment(domain.Environment{
		PasswordCipher: passwordCipher, AccessTokenCipher: tokenCipher,
	}, cipher)
	if err != nil {
		t.Fatalf("decrypt environment: %v", err)
	}
	if env.Password != "pwd" || env.AccessToken != "tok" {
		t.Fatalf("decrypted credentials = (%q, %q), want (pwd, tok)", env.Password, env.AccessToken)
	}
}

func TestUpdateBatchPlanStateUsesDecryptedCredentials(t *testing.T) {
	fake := newFakeNacosAuthServer(t, "nacos", "secret")
	fake.setInstances("demo-web",
		nacos.Instance{ServiceName: "demo-web", IP: "172.31.0.11", Port: 80, Cluster: "DEFAULT", Enabled: false},
		nacos.Instance{ServiceName: "demo-web", IP: "172.31.0.12", Port: 80, Cluster: "DEFAULT", Enabled: false},
		nacos.Instance{ServiceName: "demo-web", IP: "172.31.0.13", Port: 80, Cluster: "DEFAULT", Enabled: true},
	)
	envID, store, cipher := createEncryptedBatchEnvironment(t, fake.server.URL, domain.BatchPlanState{
		"demo-web": {CurrentGroup: 1, Phase: batchPhaseIdle},
	})
	operations := &OperationService{store: store, cipher: cipher}
	operations.updateBatchPlanState(envID, "offline", map[string]int{"demo-web": 1})
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	state := env.BatchPlanState["demo-web"]
	if state.CurrentGroup != 1 || state.Phase != batchPhaseOfflined {
		t.Fatalf("batch state after offline = %+v, want group 1 offlined", state)
	}
	fake.mu.Lock()
	logins := fake.loginCount
	fake.mu.Unlock()
	if logins == 0 {
		t.Fatal("expected Nacos login with decrypted credentials")
	}
	firstGroup := []nacos.Instance{
		{ServiceName: "demo-web", IP: "172.31.0.11", Port: 80},
		{ServiceName: "demo-web", IP: "172.31.0.12", Port: 80},
	}
	selections, err := ValidateOperationSelection(env.BatchPlan, env.BatchPlanState, "online", firstGroup)
	if err != nil {
		t.Fatalf("online after offline should pass validation: %v", err)
	}
	if selections["demo-web"] != 1 {
		t.Fatalf("online selection = %d, want 1", selections["demo-web"])
	}
}

func TestUpdateBatchPlanStateAdvancesAfterOnline(t *testing.T) {
	fake := newFakeNacosAuthServer(t, "nacos", "secret")
	fake.setInstances("demo-web",
		nacos.Instance{IP: "172.31.0.11", Port: 80, Cluster: "DEFAULT", Enabled: true},
		nacos.Instance{IP: "172.31.0.12", Port: 80, Cluster: "DEFAULT", Enabled: true},
		nacos.Instance{IP: "172.31.0.13", Port: 80, Cluster: "DEFAULT", Enabled: false},
	)
	envID, store, cipher := createEncryptedBatchEnvironment(t, fake.server.URL, domain.BatchPlanState{
		"demo-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	})
	operations := &OperationService{store: store, cipher: cipher}
	operations.updateBatchPlanState(envID, "online", map[string]int{"demo-web": 1})
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	state := env.BatchPlanState["demo-web"]
	if state.CurrentGroup != 2 || state.Phase != batchPhaseIdle {
		t.Fatalf("batch state after online = %+v, want group 2 idle", state)
	}
}

func TestUpdateBatchPlanStateWaitsForNacosVisibility(t *testing.T) {
	fake := newFakeNacosAuthServer(t, "nacos", "secret")
	stale := []nacos.Instance{
		{IP: "172.31.0.11", Port: 80, Cluster: "DEFAULT", Enabled: false},
		{IP: "172.31.0.12", Port: 80, Cluster: "DEFAULT", Enabled: false},
		{IP: "172.31.0.13", Port: 80, Cluster: "DEFAULT", Enabled: true},
	}
	current := []nacos.Instance{
		{IP: "172.31.0.11", Port: 80, Cluster: "DEFAULT", Enabled: true},
		{IP: "172.31.0.12", Port: 80, Cluster: "DEFAULT", Enabled: true},
		{IP: "172.31.0.13", Port: 80, Cluster: "DEFAULT", Enabled: false},
	}
	fake.setDelayedInstances("demo-web", 1, stale, current)
	envID, store, cipher := createEncryptedBatchEnvironment(t, fake.server.URL, domain.BatchPlanState{
		"demo-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	})
	operations := &OperationService{store: store, cipher: cipher}
	operations.updateBatchPlanState(envID, "online", map[string]int{"demo-web": 1})
	env, err := store.GetEnvironment(envID)
	if err != nil {
		t.Fatalf("get environment: %v", err)
	}
	state := env.BatchPlanState["demo-web"]
	if state.CurrentGroup != 2 || state.Phase != batchPhaseIdle {
		t.Fatalf("batch state after delayed online visibility = %+v, want group 2 idle", state)
	}
}

func TestReconcileBatchPlanLiveUsesNacosInstances(t *testing.T) {
	fake := newFakeNacosAuthServer(t, "nacos", "secret")
	fake.setInstances("demo-web",
		nacos.Instance{IP: "172.31.0.11", Port: 80, Cluster: "DEFAULT", Enabled: true},
		nacos.Instance{IP: "172.31.0.12", Port: 80, Cluster: "DEFAULT", Enabled: true},
		nacos.Instance{IP: "172.31.0.13", Port: 80, Cluster: "DEFAULT", Enabled: false},
	)
	envID, store, cipher := createEncryptedBatchEnvironment(t, fake.server.URL, domain.BatchPlanState{
		"demo-web": {CurrentGroup: 1, Phase: batchPhaseOfflined},
	})
	env, err := LoadDecryptedEnvironment(store, cipher, envID)
	if err != nil {
		t.Fatalf("load decrypted environment: %v", err)
	}
	operations := &OperationService{store: store, cipher: cipher}
	recovered, recoveries := operations.ReconcileBatchPlanLive(context.Background(), env)
	if len(recoveries) != 1 || recoveries[0].ServiceName != "demo-web" || recoveries[0].GroupIndex != 1 {
		t.Fatalf("recoveries = %+v, want demo-web group 1", recoveries)
	}
	if recovered["demo-web"].Phase != batchPhaseIdle || recovered["demo-web"].CurrentGroup != 1 {
		t.Fatalf("recovered state = %+v, want group 1 idle", recovered["demo-web"])
	}
}
