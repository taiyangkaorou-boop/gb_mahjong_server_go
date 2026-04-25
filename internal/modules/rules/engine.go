package rules

import "context"

// RuleEngine 定义业务层访问国标麻将规则计算的统一入口。
type RuleEngine interface {
	JudgeHu(ctx context.Context, input JudgeHuInput) (JudgeHuResult, error)
	CalcTing(ctx context.Context, input CalcTingInput) (CalcTingResult, error)
	CountFan(ctx context.Context, input CountFanInput) (CountFanResult, error)
}
