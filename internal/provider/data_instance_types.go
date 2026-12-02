package provider

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/corcelink/terraform-provider-corcelink/internal/client"
)

var _ datasource.DataSource = &instanceTypesDataSource{}

// NewInstanceTypesDataSource : corcelink_cloud_instance_types.
func NewInstanceTypesDataSource() datasource.DataSource { return &instanceTypesDataSource{} }

type instanceTypesDataSource struct{ c *client.Client }

type instanceTypeModel struct {
	Code            types.String `tfsdk:"code"`
	Family          types.String `tfsdk:"family"`
	VCPU            types.Int64  `tfsdk:"vcpu"`
	MemoryGB        types.Int64  `tfsdk:"memory_gb"`
	DiskGB          types.Int64  `tfsdk:"disk_gb"`
	Hourly          types.String `tfsdk:"hourly"`
	MonthlyCapCents types.Int64  `tfsdk:"monthly_cap_cents"`
	Orderable       types.Bool   `tfsdk:"orderable"`
	InterruptibleOK types.Bool   `tfsdk:"interruptible"`
	CPUClass        types.String `tfsdk:"cpu_class"`
	Availability    types.String `tfsdk:"availability"`
}

type instanceTypesModel struct {
	Family types.String        `tfsdk:"family"`
	Types  []instanceTypeModel `tfsdk:"types"`
}

func (d *instanceTypesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_cloud_instance_types"
}

func (d *instanceTypesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Types d'instance de la grille des offres, avec leurs prix ; `orderable` : famille proposée à la création.",
		Attributes: map[string]schema.Attribute{
			"family": schema.StringAttribute{Optional: true, MarkdownDescription: "Filtre : une famille (`e1`, `g1`…)."},
			"types": schema.ListNestedAttribute{Computed: true, NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"code":              schema.StringAttribute{Computed: true},
				"family":            schema.StringAttribute{Computed: true},
				"vcpu":              schema.Int64Attribute{Computed: true},
				"memory_gb":         schema.Int64Attribute{Computed: true},
				"disk_gb":           schema.Int64Attribute{Computed: true},
				"hourly":            schema.StringAttribute{Computed: true, MarkdownDescription: "Prix à l'heure en euros."},
				"monthly_cap_cents": schema.Int64Attribute{Computed: true, MarkdownDescription: "Plafond du mois, en centimes."},
				"orderable":         schema.BoolAttribute{Computed: true},
				"interruptible":     schema.BoolAttribute{Computed: true, MarkdownDescription: "Peut être interruptible."},
				"cpu_class":         schema.StringAttribute{Computed: true},
				"availability":      schema.StringAttribute{Computed: true},
			}}},
		},
	}
}

func (d *instanceTypesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.c = clientOf(req.ProviderData, &resp.Diagnostics)
}

func (d *instanceTypesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var st instanceTypesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &st)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var list struct {
		Data []struct {
			Code      string `json:"code"`
			Family    string `json:"family"`
			VCPU      int64  `json:"vcpu"`
			MemoryGB  int64  `json:"memory_gb"`
			DiskGB    int64  `json:"disk_gb"`
			CPUClass  string `json:"cpu_class"`
			Avail     string `json:"availability"`
			Orderable bool   `json:"orderable"`
			Price     struct {
				Hourly          string `json:"hourly"`
				MonthlyCapCents int64  `json:"monthly_cap_cents"`
			} `json:"price"`
			InterruptiblePrice *struct{} `json:"interruptible_price"`
		} `json:"data"`
	}
	if err := d.c.Do(ctx, http.MethodGet, "/cloud/instance-types", nil, &list); err != nil {
		apiError(&resp.Diagnostics, "Lecture des types d'instance impossible", err)
		return
	}
	st.Types = []instanceTypeModel{}
	for _, t := range list.Data {
		if !st.Family.IsNull() && st.Family.ValueString() != "" && st.Family.ValueString() != t.Family {
			continue
		}
		st.Types = append(st.Types, instanceTypeModel{Code: types.StringValue(t.Code), Family: types.StringValue(t.Family), VCPU: types.Int64Value(t.VCPU),
			MemoryGB: types.Int64Value(t.MemoryGB), DiskGB: types.Int64Value(t.DiskGB), Hourly: types.StringValue(t.Price.Hourly),
			MonthlyCapCents: types.Int64Value(t.Price.MonthlyCapCents), Orderable: types.BoolValue(t.Orderable), InterruptibleOK: types.BoolValue(t.InterruptiblePrice != nil),
			CPUClass: types.StringValue(t.CPUClass), Availability: types.StringValue(t.Avail)})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &st)...)
}
