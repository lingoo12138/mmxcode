package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/lingoo12138/mmxcode/internal/site"
)

// modelIDs reads the ids out of a model list answer.
func modelIDs(t *testing.T, body string) []string {
	t.Helper()
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, body)
	}
	ids := make([]string, 0, len(out.Data))
	for _, d := range out.Data {
		ids = append(ids, d.ID)
	}
	return ids
}

// oneModelAnswer is the site's model config, the shape it really
// answers in.
const oneModelAnswer = `{"providers":[{"providerId":"minimax","config":{` +
	`"models":{"MiniMax-M3.1-Flash":{"name":"M3.1-Flash","limit":{"context":512000,"output":128000},` +
	`"modalities":{"input":["text","image","video"]},"thinking_config":{"mode":"forced_on"},` +
	`"effort_options":["default","low","medium","high","xhigh","max"]}},` +
	`"model_order":["MiniMax-M3.1-Flash"]}}]}`

// m3Answer is the site's model config for the M3, with the limits
// MiniMax Code declares.
const m3Answer = `{"providers":[{"providerId":"minimax","config":{` +
	`"models":{"MiniMax-M3":{"name":"M3","limit":{"context":512000,"output":128000},` +
	`"modalities":{"input":["text","image","video"]},"thinking_config":{"mode":"switchable"},` +
	`"effort_options":["none","high"]}},` +
	`"model_order":["MiniMax-M3"]}}]}`

// m27Answer is the site's model config when it lists M2.7 too.
const m27Answer = `{"providers":[{"providerId":"minimax","config":{` +
	`"models":{"MiniMax-M3.1-Flash":{"name":"M3.1-Flash","limit":{"context":512000,"output":128000},` +
	`"modalities":{"input":["text","image","video"]},"thinking_config":{"mode":"forced_on"},` +
	`"effort_options":["default","low","medium","high","xhigh","max"]},` +
	`"MiniMax-M2.7":{"name":"M2.7","limit":{"context":200000,"output":128000},` +
	`"modalities":{"input":["text"]},"thinking_config":{"mode":"on"}}},` +
	`"model_order":["MiniMax-M3.1-Flash","MiniMax-M2.7"]}}]}`

// TestTheRealLimitsAreServedNotTheAdvertisedOnes says the gateway
// serves the limits the endpoint really allows.
//
// 站点的 model config 对 M3 那一族说 512000/128000，那是 MiniMax Code
// 自己声明的一份保守说法：接口其实收 1048576 个输入 token 和 524288 个
// 输出 token。照声明的数报，代理会在历史还没满一半的时候就去压缩它。
func TestTheRealLimitsAreServedNotTheAdvertisedOnes(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(m3Answer))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []struct {
			ID    string                        `json:"id"`
			Limit struct{ Context, Output int } `json:"limit"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, w.Body.String())
	}
	// 名单里还有网关补上的那些（站点不说了、但还答得的）：站点说的那个
	// 摆在最前面，限额要看的是它。
	if len(body.Data) == 0 {
		t.Fatalf("the list is empty: %s", w.Body.String())
	}
	m := body.Data[0]
	if m.ID != "MiniMax-M3" {
		t.Fatalf("the model = %q, want MiniMax-M3", m.ID)
	}
	if m.Limit.Context != 1048576 || m.Limit.Output != 524288 {
		t.Fatalf("the limits = %d/%d, want 1048576/524288", m.Limit.Context, m.Limit.Output)
	}
}

// TestTheModelListIsTheSitesOwn says the list comes from the site.
//
// 网关原来给的是它自己知道的那一份 —— 那是照着参考实现抄下来的，抄的
// 时候站点上的模型还叫 MiniMax-M3.1-Flash-Preview。站点后来改了名，
// 抄的那一份就旧了：客户端照着它挑模型，挑不到现在这个。
//
// 站点说的那份排在最前面：它改了就跟着改。后面那些是网关补上的（站点
// 不说了、但还答得的那些）。
func TestTheModelListIsTheSitesOwn(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != site.ModelsPath {
			t.Errorf("path = %s, want %s", r.URL.Path, site.ModelsPath)
			return
		}
		w.Write([]byte(oneModelAnswer))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	ids := modelIDs(t, w.Body.String())
	if len(ids) == 0 || ids[0] != "MiniMax-M3.1-Flash" {
		t.Fatalf("ids = %v, want the site's own one first", ids)
	}
}

// TestTheModelsTheSiteDoesNotListAreServed says the gateway serves the
// models the site answers with but does not list.
//
// 站点的名单上现在没有 M2.7 了（它只摆 M4、DeepSeek-Flash、M3.1-Flash），
// 可是 M2.7 还答得了。客户端照着名单挑模型，就挑不到它 —— 网关得把它
// 补上。
func TestTheModelsTheSiteDoesNotListAreServed(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(oneModelAnswer))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	ids := modelIDs(t, w.Body.String())
	for _, want := range []string{"MiniMax-M2.7", "MiniMax-M2.7-highspeed"} {
		found := false
		for _, id := range ids {
			if id == want {
				found = true
			}
		}
		if !found {
			t.Errorf("the list %v has no %s: the site answers with it", ids, want)
		}
	}
}

// TestAModelTheSiteListsIsNotAddedTwice says the extras do not double up.
//
// 站点哪一天又把 M2.7 摆上去了，网关就不该摆两份：客户端的模型选择器
// 里同一个模型出现两次，是要挑花眼的。
func TestAModelTheSiteListsIsNotAddedTwice(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(m27Answer))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	ids := modelIDs(t, w.Body.String())
	n := 0
	for _, id := range ids {
		if id == "MiniMax-M2.7" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the list %v has M2.7 %d times, want once", ids, n)
	}
}

// TestTheSiteIsAskedOnceForTheList says the list is kept for a while.
//
// 模型列表一年也换不了几回。客户端问一次就让它跑一趟 MiniMax，是把
// 一个本地的东西做成了网络调用。
func TestTheSiteIsAskedOnceForTheList(t *testing.T) {
	var asked int64
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == site.ModelsPath {
			atomic.AddInt64(&asked, 1)
		}
		w.Write([]byte(oneModelAnswer))
	})
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		w := httptest.NewRecorder()
		h.gw.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
		}
	}
	if n := atomic.LoadInt64(&asked); n != 1 {
		t.Fatalf("the site was asked %d times, want 1", n)
	}
}

// TestTheModelListCarriesWhatMagpieNeeds says the list says what the
// models are like, and not only their names.
//
// magpie 要 context/output、能不能读图、思考档位，所以这些字段都
// 给上。别的客户端（OpenAI 形状的那些）会忽略多出来的字段。
func TestTheModelListCarriesWhatMagpieNeeds(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"whatever"}]}`))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	var body struct {
		Data []struct {
			ID         string                        `json:"id"`
			Limit      struct{ Context, Output int } `json:"limit"`
			Modalities struct {
				Input  []string `json:"input"`
				Output []string `json:"output"`
			} `json:"modalities"`
			Reasoning bool     `json:"reasoning"`
			Thinking  string   `json:"thinking"`
			Efforts   []string `json:"efforts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, w.Body.String())
	}
	if len(body.Data) == 0 {
		t.Fatalf("the list is empty: %s", w.Body.String())
	}
	m := body.Data[0]
	if m.Limit.Context == 0 || m.Limit.Output == 0 {
		t.Errorf("the limits = %+v, want them said", m.Limit)
	}
	if len(m.Modalities.Input) == 0 {
		t.Errorf("the input modalities = %v, want them said", m.Modalities.Input)
	}
	if !m.Reasoning {
		t.Errorf("the model does not reason: %+v", m)
	}
	if m.Thinking == "" {
		t.Errorf("the thinking is not said: %+v", m)
	}
}

// TestTheModelListCarriesTheNames says every model says what it is
// called, not only its id.
//
// 站点给的名字是 "M3.1-Flash" 这种好看的名字，id 是 "MiniMax-M3.1-Flash"。
// magpie 的模型选择器摆的是 name：只给 id 的话，选择器里全是
// "MiniMax-M3.1-Flash" 这样的机器名。参考实现也是给名字的（modelOf 里
// name: str(d, "name") ?? id）。
func TestTheModelListCarriesTheNames(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(oneModelAnswer))
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, w.Body.String())
	}
	if len(body.Data) == 0 {
		t.Fatalf("the list is empty: %s", w.Body.String())
	}
	m := body.Data[0]
	if m.Name != "M3.1-Flash" {
		t.Errorf("name = %q, want %q", m.Name, "M3.1-Flash")
	}
}

// TestTheBuiltInListCarriesTheNamesToo says the built-in list names its
// models as well.
//
// 站点答不上来的时候摆的是内置的那一份：那份也带名字。名字是空的比没有
// 名字更坏 —— magpie 会拿它当模型的名字摆出来。
func TestTheBuiltInListCarriesTheNamesToo(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	var body struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, w.Body.String())
	}
	if len(body.Data) == 0 {
		t.Fatalf("the list is empty: %s", w.Body.String())
	}
	for _, m := range body.Data {
		if m.Name == "" {
			t.Errorf("the model %q has no name: %s", m.ID, w.Body.String())
		}
	}
}

// TestTheBuiltInListIsServedWhenTheSiteIsSilent says the built-in list
// is what is served when the site cannot be reached.
func TestTheBuiltInListIsServedWhenTheSiteIsSilent(t *testing.T) {
	h := newHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	w := httptest.NewRecorder()
	h.gw.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code = %d, body = %s", w.Code, w.Body.String())
	}
	ids := modelIDs(t, w.Body.String())
	found := false
	for _, id := range ids {
		if id == "MiniMax-M3.1-Flash" {
			found = true
		}
	}
	if !found {
		t.Fatalf("ids = %v, want the built-in one", ids)
	}
}
