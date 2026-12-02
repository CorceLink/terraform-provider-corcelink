package provider

import (
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

// Délais d'attente d'une ressource qui change d'état.
const (
	createTimeout = 15 * time.Minute
	deleteTimeout = 10 * time.Minute
)

func clientOf(data any, diags *diag.Diagnostics) *client.Client {
	if data == nil {
		return nil // fournisseur pas encore configuré (validation)
	}
	c, ok := data.(*client.Client)
	if !ok {
		diags.AddError("Fournisseur mal configuré", fmt.Sprintf("type inattendu %T", data))
		return nil
	}
	return c
}

func apiError(diags *diag.Diagnostics, what string, err error) {
	diags.AddError(what, err.Error())
}
