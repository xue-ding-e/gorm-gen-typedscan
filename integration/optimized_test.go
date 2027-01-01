//go:build postgres && optimized

package integration

import (
	"gorm.io/gen"

	"github.com/xue-ding-e/gorm-gen-typedscan/integration/query"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

func preparedRoot(source query.IRecordDo) gen.ReadQuery[model.Record] {
	return gen.NewReadQuery[model.Record](source, nil)
}
