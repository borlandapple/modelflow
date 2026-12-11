package repository

import (
	"reflect"
	"testing"
)

func TestClipLatencyOutliers(t *testing.T) {
	tests := []struct {
		name   string
		input  []int64
		expect []int64
	}{
		{
			name:   "空样本",
			input:  nil,
			expect: nil,
		},
		{
			name:   "小延迟不裁剪（mock 模型）",
			input:  []int64{100, 200, 300},
			expect: []int64{100, 200, 300},
		},
		{
			name:   "思考未关的 48s 样本截断到中位数×3",
			input:  []int64{1600, 1700, 1800, 48949, 1600},
			expect: []int64{1600, 1700, 1800, 5100, 1600},
		},
		{
			name:   "低于 5s 的模型不因倍数被误裁",
			input:  []int64{20, 30, 150},
			expect: []int64{20, 30, 150},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := clipLatencyOutliers(tc.input)
			if !reflect.DeepEqual(got, tc.expect) {
				t.Errorf("clipLatencyOutliers(%v) = %v, want %v", tc.input, got, tc.expect)
			}
		})
	}
}
