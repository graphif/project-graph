package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/graphif/project-graph/sdk"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

type Runtime struct {
	mu     sync.Mutex
	code   []byte
	engine wazero.Runtime
	module api.Module
	closed bool
}

func NewRuntime(code []byte) *Runtime { return &Runtime{code: code} }
func (r *Runtime) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.engine != nil {
		r.engine.Close(context.Background())
	}
	r.code = nil
}
func (r *Runtime) Invoke(ctx context.Context, export string, payload []byte) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, fmt.Errorf("扩展已停用")
	}
	if len(payload) > 4<<20 || len(r.code) > 8<<20 {
		return nil, fmt.Errorf("超出扩展大小限制")
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if r.engine == nil {
		r.engine = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(256).WithCloseOnContextDone(true))
	}
	if r.module == nil || r.module.IsClosed() {
		module, err := r.engine.InstantiateWithConfig(ctx, r.code, wazero.NewModuleConfig().WithName("").WithStartFunctions())
		if err != nil {
			return nil, err
		}
		r.module = module
	}
	fn := r.module.ExportedFunction(export)
	mem := r.module.ExportedMemory("memory")
	if fn == nil || mem == nil {
		return nil, fmt.Errorf("扩展缺少 %s 或 memory", export)
	}
	const offset = 65536
	need := offset + uint32(len(payload))
	if need > mem.Size() {
		if _, ok := mem.Grow((need - mem.Size() + 65535) / 65536); !ok {
			return nil, fmt.Errorf("扩展内存不足")
		}
	}
	if !mem.Write(offset, payload) {
		return nil, fmt.Errorf("写入扩展参数失败")
	}
	result, err := fn.Call(ctx, offset, uint64(len(payload)))
	if err != nil {
		return nil, err
	}
	if len(result) != 1 {
		return nil, fmt.Errorf("扩展返回值无效")
	}
	ptr, length := uint32(result[0]>>32), uint32(result[0])
	if length > 4<<20 {
		return nil, fmt.Errorf("扩展返回数据过大")
	}
	b, ok := mem.Read(ptr, length)
	if !ok {
		return nil, fmt.Errorf("扩展返回范围无效")
	}
	return append([]byte(nil), b...), nil
}
func (r *Runtime) Layout(ctx context.Context, export string, input any) (sdk.LayoutPlan, error) {
	var plan sdk.LayoutPlan
	data, err := json.Marshal(input)
	if err != nil {
		return plan, err
	}
	msg, err := json.Marshal(sdk.Message{Type: "prg:layout.request", Version: 1, Payload: data})
	if err != nil {
		return plan, err
	}
	raw, err := r.Invoke(ctx, export, msg)
	if err != nil {
		return plan, err
	}
	var response sdk.Message
	if err := json.Unmarshal(raw, &response); err != nil {
		return plan, err
	}
	if response.Version != 1 {
		return plan, fmt.Errorf("不支持的布局版本")
	}
	if err := json.Unmarshal(response.Payload, &plan); err != nil {
		return plan, err
	}
	switch response.Type {
	case "prg:layout.positions":
		var payload struct{ Positions map[string][]*float64 }
		if err := json.Unmarshal(response.Payload, &payload); err != nil {
			return plan, err
		}
		for _, coords := range payload.Positions {
			if len(coords) != 2 || coords[0] == nil || coords[1] == nil {
				return plan, fmt.Errorf("请为每个目标提供两个坐标")
			}
		}
		if len(plan.Positions) == 0 {
			return plan, fmt.Errorf("布局缺少目标坐标")
		}
		for id, pos := range plan.Positions {
			if id == "" || math.Abs(pos[0]) > 1e12 || math.Abs(pos[1]) > 1e12 {
				return plan, fmt.Errorf("无效布局坐标")
			}
		}
	case "prg:layout.tree":
		if len(plan.Positions) != 0 || math.IsNaN(plan.Spacing) || plan.Spacing < 1 || plan.Spacing > 10000 {
			return plan, fmt.Errorf("无效节点间距")
		}
	default:
		return plan, fmt.Errorf("不支持的布局响应")
	}
	return plan, nil
}
