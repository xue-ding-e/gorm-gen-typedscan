package main

import (
	"log"

	"gorm.io/gen"

	"github.com/xue-ding-e/gorm-gen-typedscan/generate"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

func main() {
	models := []any{model.Record{}}
	g := gen.NewGenerator(gen.Config{
		OutPath: "query",
		Mode:    gen.WithQueryInterface,
	})
	g.ApplyBasic(models...)
	g.Execute()
	if err := generate.WriteFile("query/bindings.gen.go", "query", models...); err != nil {
		log.Fatal(err)
	}
}
