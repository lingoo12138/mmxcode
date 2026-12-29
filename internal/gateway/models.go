package gateway

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/lingoo12138/mmxcode/internal/account"
	"github.com/lingoo12138/mmxcode/internal/site"
)

// modelsTTL is how long the site's model list is kept.
//
// 模型的名单一年也换不了几回。客户端问一次就让它跑一趟 MiniMax，是把
// 一个本地能回答的东西做成了网络调用。
const modelsTTL = 10 * time.Minute

// modelsFallbackTTL is how long the built-in list is kept when the
// site could not be reached.
//
// 比真的那份短：站点暂时答不上来，过一会儿就该再问一次。
const modelsFallbackTTL = time.Minute

// modelsTimeout is how long the site has to answer the model list.
const modelsTimeout = 5 * time.Second

// liveModels reads the site's own model list.
//
// 问的时候不带账号的令牌：站点没有令牌也答，而带令牌去问有可能在路上
// 把令牌续了 —— 一份模型名单不值得换一把新令牌。
func (s *Server) liveModels(ctx context.Context) ([]site.Model, error) {
	if s.Mgr == nil || s.Mgr.Up == nil {
		return nil, errors.New("models: there is no upstream client")
	}
	ctx, cancel := context.WithTimeout(ctx, modelsTimeout)
	defer cancel()
	body, err := s.Mgr.Up.Models(ctx, s.UpstreamBase, "")
	if err != nil {
		return nil, err
	}
	ms := account.ParseModels(body)
	if len(ms) == 0 {
		return nil, errors.New("models: the site's answer has no models in it")
	}
	// 站点声明的数是保守的，报真的数：照声明的数用，代理会在历史还没
	// 满一半的时候就去压缩它。
	return site.ApplyVerifiedLimits(ms), nil
}

// extraModels are the models the site answers with but does not list.
//
// 站点的名单上现在没有 M2.7 了（它只摆 M4、DeepSeek-Flash、M3.1-Flash），
// 可是 M2.7 还答得了 —— 客户端照着名单挑，就挑不到它。
//
// 所以网关在站点那份之外补上这些：站点说的那份是真的（它改了就跟着改），
// 补上的这些是「站点不说了、但还答得」的。
//
// 内置的那份名单（site.FallbackModels）里也有它们：站点读不到的时候，
// 摆的也是这一份。
var extraModels = []site.Model{
	{
		ID: "MiniMax-M2.7", Name: "M2.7",
		Context: 200000, Output: 128000,
		Inputs:   []string{"text"},
		Thinking: site.ThinkingOn,
	},
	{
		ID: "MiniMax-M2.7-highspeed", Name: "M2.7-highspeed",
		Context: 200000, Output: 128000,
		Inputs:   []string{"text"},
		Thinking: site.ThinkingOn,
	},
}

// withExtraModels gives the site's list with the extra models added.
//
// 站点已经摆着的那些不动：那是站点说的，它改了就跟着改。补上去的是站
// 点不说的那些（它还答得，只是名单上没了）。站点哪一天又把 M2.7 摆上去
// 了，就不补第二份 —— 客户端的模型选择器里同一个模型出现两次，是要挑花
// 眼的。
func withExtraModels(ms []site.Model) []site.Model {
	out := append([]site.Model(nil), ms...)
	for _, e := range extraModels {
		listed := false
		for _, m := range out {
			if m.ID == e.ID {
				listed = true
				break
			}
		}
		if listed {
			continue
		}
		out = append(out, e)
	}
	return out
}

// modelsFor gives the models the site has.
//
// 站点的那份读到了就留着，读不到就摆内置的那份：内置的那份是站点已
// 知有的东西，比一份空名单好。
func (s *Server) modelsFor(ctx context.Context) []site.Model {
	s.modelsMu.Lock()
	defer s.modelsMu.Unlock()

	if s.models != nil {
		ttl := modelsTTL
		if !s.modelsLive {
			ttl = modelsFallbackTTL
		}
		if time.Since(s.modelsAt) < ttl {
			return s.models
		}
	}

	ms, err := s.liveModels(ctx)
	if err != nil {
		log.Printf("models: the site's list could not be read: %v", err)
		s.models = withExtraModels(site.FallbackModels())
		s.modelsLive = false
		s.modelsAt = time.Now()
		return s.models
	}
	s.models = withExtraModels(ms)
	s.modelsLive = true
	s.modelsAt = time.Now()
	return s.models
}

// modelEntry gives one model as the API tells it.
//
// magpie 还要 context/output、能不能读图、思考档位，所以这些字段都
// 给上：别的客户端（OpenAI 形状的那些）会忽略多出来的字段。
//
// name 是模型的名字：站点给的是 "M3.1-Flash" 这种好看的名字，id 是
// "MiniMax-M3.1-Flash"。magpie 的模型选择器摆的是 name —— 只给 id 的话，
// 选择器里全是机器名。参考实现也是给名字的（modelOf 里 name: str(d,
// "name") ?? id）。
func modelEntry(m site.Model) map[string]any {
	inputs := m.Inputs
	if len(inputs) == 0 {
		inputs = []string{"text"}
	}
	efforts := m.Efforts
	if efforts == nil {
		efforts = []string{}
	}
	// 名字空了就用 id：空的名字比没有名字更坏 —— magpie 会把它当模型
	// 的名字摆出来。
	name := m.Name
	if name == "" {
		name = m.ID
	}
	return map[string]any{
		"id": m.ID, "object": "model", "owned_by": "minimax",
		"name": name,
		"limit": map[string]any{
			"context": m.Context,
			"output":  m.Output,
		},
		"modalities": map[string]any{
			"input":  inputs,
			"output": []string{"text"},
		},
		"reasoning": m.Thinking != site.ThinkingOff,
		"thinking":  string(m.Thinking),
		"efforts":   efforts,
	}
}
