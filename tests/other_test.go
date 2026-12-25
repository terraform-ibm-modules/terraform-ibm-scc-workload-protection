// Tests in this file are run in the PR pipeline and the continuous testing pipeline
package test

import (
	"testing"

	"github.com/IBM/go-sdk-core/v5/core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/cloudinfo"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/testaddons"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/testhelper"
)

const advancedExampleDir = "examples/advanced"
const basicExampleDir = "examples/basic"

func setupOptions(t *testing.T, prefix string, dir string) *testhelper.TestOptions {
	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:                    t,
		TerraformDir:               dir,
		Prefix:                     prefix,
		CheckApplyResultForUpgrade: true,
	})
	return options
}

func TestRunBasicExample(t *testing.T) {
	t.Parallel()

	options := setupOptions(t, "scc-wp", basicExampleDir)

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestRunAdvancedExample(t *testing.T) {
	t.Parallel()

	options := setupOptions(t, "scc-wp-adv", advancedExampleDir)
	options.TerraformVars = map[string]any{
		"existing_app_config_crn": permanentResources["app_config_crn"],
	}

	output, err := options.RunTest()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestAddonDefaultConfiguration(t *testing.T) {
	t.Parallel()
	options := testaddons.TestAddonsOptionsDefault(&testaddons.TestAddonOptions{
		Testing:       t,
		Prefix:        "scc-def",
		ResourceGroup: resourceGroup,
		// Override the app_config_crn reference mapping so the existing App Config instance is used
		OverrideInputMappings: core.BoolPtr(true),
		QuietMode:             true, // Suppress logs except on failure
	})

	options.AddonConfig = cloudinfo.NewAddonConfigTerraform(
		options.Prefix,
		"deploy-arch-ibm-scc-workload-protection",
		"fully-configurable",
		map[string]interface{}{
			"region":         "us-south",
			"app_config_crn": permanentResources["app_config_crn"],
		},
	)

	options.AddonConfig.Dependencies = []cloudinfo.AddonConfig{
		// Disable App Config (an existing instance is used via app_config_crn), AT, ICL and Mon
		{
			OfferingName:   "deploy-arch-ibm-apprapp",
			OfferingFlavor: "fully-configurable",
			Enabled:        core.BoolPtr(false),
		},
		{
			OfferingName:   "deploy-arch-ibm-activity-tracker",
			OfferingFlavor: "fully-configurable",
			Enabled:        core.BoolPtr(false),
		},
		{
			OfferingName:   "deploy-arch-ibm-cloud-logs",
			OfferingFlavor: "fully-configurable",
			Enabled:        core.BoolPtr(false),
		},
		{
			OfferingName:   "deploy-arch-ibm-cloud-monitoring",
			OfferingFlavor: "fully-configurable",
			Enabled:        core.BoolPtr(false),
		},
	}

	err := options.RunAddonTest()
	require.NoError(t, err)
}
