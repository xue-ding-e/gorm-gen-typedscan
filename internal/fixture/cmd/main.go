package main

import (
	"log"

	"github.com/xue-ding-e/gorm-gen-typedscan/generate"
	"github.com/xue-ding-e/gorm-gen-typedscan/internal/fixture/model"
)

func main() {
	if err := generate.WriteFile("internal/fixture/read/bindings.gen.go", "read",
		model.Record{}, model.Item{}, model.Hooked{}, model.Complex{}, model.Summary{}); err != nil {
		log.Fatal(err)
	}
}
