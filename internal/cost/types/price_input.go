package types

import (
	"fmt"
	"math"
	"strings"

	apperrors "github.com/modelflow/modelflow/pkg/errors"
)

// 价格录入单位。内部统一以「每 1K Token」存储，避免账本历史口径漂移。
const (
	PriceUnitPer1K = "1k"
	PriceUnitPer1M = "1m"
)

// PriceInput 是创建价格版本时允许的请求字段。
//
// 兼容两种录入方式：
//  1. 沿用 input_price_per_1k / output_price_per_1k 字段，用 price_unit（或 unit）
//     指明录入单位；per_1m 时数值自动除以 1000。
//  2. 直接提交 input_price_per_1m / output_price_per_1m 字段，无需指定单位。
//
// 缓存命中价用指针区分「未配置」(nil，跟随输入价) 与「显式 0 元」(免费)。
type PriceInput struct {
	PriceUnit        string   `json:"price_unit"`
	Unit             string   `json:"unit"`
	InputPricePer1K  float64  `json:"input_price_per_1k"`
	OutputPricePer1K float64  `json:"output_price_per_1k"`
	CachedPricePer1K *float64 `json:"cached_price_per_1k"`
	InputPricePer1M  float64  `json:"input_price_per_1m"`
	OutputPricePer1M float64  `json:"output_price_per_1m"`
	CachedPricePer1M *float64 `json:"cached_price_per_1m"`
}

// PriceValues 是归一化后的内部价格（每 1K Token）。
type PriceValues struct {
	Input     float64
	Output    float64
	Cached    float64
	CachedSet bool
}

// ParsePriceInput 把任意受支持的录入单位换算成内部每 1K 口径。
func ParsePriceInput(in PriceInput) (PriceValues, error) {
	divisor, err := priceUnitDivisor(in.PriceUnit, in.Unit)
	if err != nil {
		return PriceValues{}, err
	}

	v := PriceValues{
		Input:  in.InputPricePer1K / divisor,
		Output: in.OutputPricePer1K / divisor,
	}
	if in.InputPricePer1M != 0 {
		v.Input = in.InputPricePer1M / 1000
	}
	if in.OutputPricePer1M != 0 {
		v.Output = in.OutputPricePer1M / 1000
	}
	if in.CachedPricePer1K != nil {
		v.Cached = *in.CachedPricePer1K / divisor
		v.CachedSet = true
	}
	if in.CachedPricePer1M != nil {
		v.Cached = *in.CachedPricePer1M / 1000
		v.CachedSet = true
	}

	for _, x := range []float64{v.Input, v.Output, v.Cached} {
		if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 {
			return PriceValues{}, apperrors.New(apperrors.ErrInvalidParam,
				"prices must be finite non-negative numbers", nil)
		}
	}
	return v, nil
}

// priceUnitDivisor 返回录入单位到每 1K 口径的除数。
func priceUnitDivisor(units ...string) (float64, error) {
	for _, raw := range units {
		u := strings.ToLower(strings.TrimSpace(raw))
		if u == "" {
			continue
		}
		switch u {
		case "1k", "k", "per_1k", "per1k", "1000":
			return 1, nil
		case "1m", "m", "per_1m", "per1m", "1000000":
			return 1000, nil
		default:
			return 0, apperrors.New(apperrors.ErrInvalidParam,
				fmt.Sprintf("unsupported price_unit %q (expected 1k or 1m)", raw), nil)
		}
	}
	return 1, nil
}
