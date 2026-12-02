// Fournisseur Terraform de CorceLink : projets, clés SSH, réseaux privés et instances du cloud public, par l'API v1.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/corcelink/terraform-provider-corcelink/internal/provider"
)

// version est posée à la construction (goreleaser : -ldflags "-X main.version=…").
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "lancer le fournisseur en mode débogage (delve)")
	flag.Parse()
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/corcelink/corcelink",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err.Error())
	}
}
