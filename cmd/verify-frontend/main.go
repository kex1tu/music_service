package main

import (
	"fmt"
	"log"
	"os"

	"music-manager/web"
)

func main() {
	assets := os.DirFS("web/dist")
	if err := web.ValidateAppAssets(assets); err != nil {
		log.Fatal(err)
	}
	fmt.Println("frontend assets verified")
}
