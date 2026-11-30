// Tests in this file are run in the PR pipeline and the continuous testing pipeline
package test

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/gruntwork-io/terratest/modules/files"
	"github.com/gruntwork-io/terratest/modules/logger"
	"github.com/gruntwork-io/terratest/modules/random"
	"github.com/gruntwork-io/terratest/modules/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/common"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/testhelper"
	"github.com/terraform-ibm-modules/ibmcloud-terratest-wrapper/testschematic"
)

/*
Global variables
*/
const resourceGroup = "geretain-test-resources"
const cdrExampleDir = "examples/cdr"
const rtCspmExampleDir = "examples/rt_cspm"
const cdrAndRtCspmExampleDir = "examples/cdr_and_rt_cspm"
const fullyConfigurableDADir = "solutions/fully-configurable"
const yamlLocation = "../common-dev-assets/common-go-assets/common-permanent-resources.yaml"
const existingResourcesRTCSPM = "./existing-resources-rt-cspm"
const terraformVersion = "terraform_v1.12.2" // This should match the version in the ibm_catalog.json

var validRegions = []string{
	"us-south",
	"us-east",
	"eu-de",
	"eu-es",
	"eu-gb",
	"jp-osa",
	"jp-tok",
	"br-sao",
	"ca-tor",
	"au-syd",
}
var permanentResources map[string]interface{}

// getRandomRegion returns a random region from the validRegions slice using crypto/rand
func getRandomRegion() string {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(validRegions))))
	if err != nil {
		panic(fmt.Sprintf("failed to generate random region: %v", err))
	}
	return validRegions[n.Int64()]
}

var (
	rtCspmRegion       string
	rtCspmAppConfigCRN string
	rtCspmENCRN        string
)

func TestMain(m *testing.M) {
	// Read the YAML file contents
	var err error
	permanentResources, err = common.LoadMapFromYaml(yamlLocation)
	if err != nil {
		log.Fatal(err)
	}

	// ------------------------------------------------------------------------------------
	// Provision the shared enterprise App Config and Event Notifications instances
	// ------------------------------------------------------------------------------------
	t := &testing.T{}
	rtCspmRegion = getRandomRegion()
	prefix := fmt.Sprintf("rt-cspm-pre-%s", strings.ToLower(random.UniqueID()))
	tempTerraformDir, err := files.CopyTerraformFolderToTemp(existingResourcesRTCSPM, prefix)
	if err != nil {
		log.Fatal(err)
	}
	logger.Log(t, "Tempdir: ", tempTerraformDir)

	existingTerraformOptions := terraform.WithDefaultRetryableErrors(t, &terraform.Options{
		TerraformDir: tempTerraformDir,
		Vars: map[string]any{
			"prefix":        prefix,
			"region":        rtCspmRegion,
			"resource_tags": common.GetTagsFromTravis(),
		},
		// Set Upgrade to true to ensure latest version of providers and modules are used by terratest.
		// This is the same as setting the -upgrade=true flag with terraform.
		Upgrade: true,
	})

	_, err = terraform.WorkspaceSelectOrNewContextE(t, context.Background(), existingTerraformOptions, prefix)
	if err == nil {
		_, err = terraform.InitAndApplyContextE(t, context.Background(), existingTerraformOptions)
	}
	if err == nil {
		rtCspmAppConfigCRN, err = terraform.OutputContextE(t, context.Background(), existingTerraformOptions, "app_config_crn")
	}
	if err == nil {
		rtCspmENCRN, err = terraform.OutputContextE(t, context.Background(), existingTerraformOptions, "event_notifications_crn")
	}

	code := 1
	if err != nil {
		log.Printf("Provisioning of shared RT CSPM pre-req resources failed: %v", err)
	} else {
		code = m.Run()
	}

	// ------------------------------------------------------------------------------------
	// Destroy the shared resources
	// ------------------------------------------------------------------------------------
	envVal, _ := os.LookupEnv("DO_NOT_DESTROY_ON_FAILURE")
	if code != 0 && strings.ToLower(envVal) == "true" {
		fmt.Println("Terratest failed. Debug the test and delete resources manually.")
	} else {
		logger.Log(t, "START: Destroy (prereq resources)")
		if _, destroyErr := terraform.DestroyContextE(t, context.Background(), existingTerraformOptions); destroyErr != nil {
			log.Printf("Destroy of shared RT CSPM pre-req resources failed: %v", destroyErr)
			code = 1
		} else if _, wsErr := terraform.WorkspaceDeleteContextE(t, context.Background(), existingTerraformOptions, prefix); wsErr != nil {
			log.Printf("Delete of workspace %s failed: %v", prefix, wsErr)
		}
		logger.Log(t, "END: Destroy (prereq resources)")
	}

	os.Exit(code)
}

func TestRunCDRExample(t *testing.T) {
	t.Parallel()

	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:                    t,
		TerraformDir:               cdrExampleDir,
		Prefix:                     "scc-wp-cdr",
		CheckApplyResultForUpgrade: true,
		Region:                     getRandomRegion(),
	})
	options.TerraformVars = map[string]any{
		"prefix":                  options.Prefix,
		"existing_app_config_crn": permanentResources["app_config_crn"],
	}

	options.IgnoreUpdates = testhelper.Exemptions{
		List: []string{
			"module.scc_wp_cdr.module.cdr[0].module.code_engine_app.ibm_code_engine_app.ce_app",
		},
	}

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestRunRTCSPMExample(t *testing.T) {

	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:                    t,
		TerraformDir:               rtCspmExampleDir,
		Prefix:                     "rt-cspm",
		CheckApplyResultForUpgrade: true,
		Region:                     rtCspmRegion,
	})

	options.TerraformVars = map[string]any{
		"prefix":                           options.Prefix,
		"existing_app_config_crn":          rtCspmAppConfigCRN,
		"existing_event_notifications_crn": rtCspmENCRN,
		"region":                           rtCspmRegion,
	}

	options.IgnoreUpdates = testhelper.Exemptions{
		List: []string{
			"module.scc_wp.module.rt_cspm[0].module.code_engine_app[0].ibm_code_engine_app.ce_app",
		},
	}

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestRunCDRAndRTCSPMExample(t *testing.T) {

	options := testhelper.TestOptionsDefaultWithVars(&testhelper.TestOptions{
		Testing:                    t,
		TerraformDir:               cdrAndRtCspmExampleDir,
		Prefix:                     "cdr-rt-cspm",
		CheckApplyResultForUpgrade: true,
		Region:                     rtCspmRegion,
	})

	options.TerraformVars = map[string]any{
		"prefix":                           options.Prefix,
		"existing_app_config_crn":          rtCspmAppConfigCRN,
		"existing_event_notifications_crn": rtCspmENCRN,
		"region":                           rtCspmRegion,
	}

	options.IgnoreUpdates = testhelper.Exemptions{
		List: []string{
			"module.scc_wp.module.cdr[0].module.code_engine_app.ibm_code_engine_app.ce_app",
		},
	}

	output, err := options.RunTestConsistency()
	assert.Nil(t, err, "This should not have errored")
	assert.NotNil(t, output, "Expected some output")
}

func TestFullyConfigurable(t *testing.T) {
	t.Parallel()

	var region = getRandomRegion()

	// ------------------------------------------------------------------------------------
	// Deploy DA, using the existing permanent App Config instance
	// ------------------------------------------------------------------------------------
	options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
		Testing: t,
		Prefix:  "wp-da",
		TarIncludePatterns: []string{
			"*.tf",
			"modules/*/*.tf",
			"modules/scripts/*.sh",
			"modules/account_check/scripts/*.sh",
			fullyConfigurableDADir + "/*.tf",
		},
		ResourceGroup:          resourceGroup,
		TemplateFolder:         fullyConfigurableDADir,
		Tags:                   []string{"test-schematic", "scc-wp-da-fc"},
		DeleteWorkspaceOnFail:  false,
		WaitJobCompleteMinutes: 60,
		Region:                 region,
		TerraformVersion:       terraformVersion,
	})

	options.TerraformVars = []testschematic.TestSchematicTerraformVar{
		{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
		{Name: "existing_resource_group_name", Value: resourceGroup, DataType: "string"},
		{Name: "region", Value: options.Region, DataType: "string"},
		{Name: "scc_workload_protection_instance_tags", Value: options.Tags, DataType: "list(string)"},
		{Name: "scc_workload_protection_resource_key_tags", Value: options.Tags, DataType: "list(string)"},
		{Name: "scc_workload_protection_access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
		{Name: "prefix", Value: options.Prefix, DataType: "string"},
		{Name: "app_config_crn", Value: permanentResources["app_config_crn"], DataType: "string"},
		{Name: "ibmcloud_resource_controller_api_endpoint", Value: "https://resource-controller.cloud.ibm.com", DataType: "string"},
	}
	err := options.RunSchematicTest()
	assert.Nil(t, err, "This should not have errored")
}

func TestFullyConfigurableUpgrade(t *testing.T) {
	t.Parallel()

	// ------------------------------------------------------------------------------------
	// Deploy DA, using the existing permanent App Config instance
	// ------------------------------------------------------------------------------------
	options := testschematic.TestSchematicOptionsDefault(&testschematic.TestSchematicOptions{
		Testing: t,
		Prefix:  "wp-da",
		TarIncludePatterns: []string{
			"*.tf",
			"modules/*/*.tf",
			"modules/scripts/*.sh",
			"modules/account_check/scripts/*.sh",
			fullyConfigurableDADir + "/*.tf",
		},
		ResourceGroup:              resourceGroup,
		TemplateFolder:             fullyConfigurableDADir,
		Tags:                       []string{"test-schematic"},
		DeleteWorkspaceOnFail:      false,
		WaitJobCompleteMinutes:     60,
		CheckApplyResultForUpgrade: true,
		Region:                     rtCspmRegion,
		TerraformVersion:           terraformVersion,
	})

	options.TerraformVars = []testschematic.TestSchematicTerraformVar{
		{Name: "ibmcloud_api_key", Value: options.RequiredEnvironmentVars["TF_VAR_ibmcloud_api_key"], DataType: "string", Secure: true},
		{Name: "existing_resource_group_name", Value: resourceGroup, DataType: "string"},
		{Name: "region", Value: options.Region, DataType: "string"},
		{Name: "scc_workload_protection_instance_tags", Value: options.Tags, DataType: "list(string)"},
		{Name: "scc_workload_protection_resource_key_tags", Value: options.Tags, DataType: "list(string)"},
		{Name: "scc_workload_protection_access_tags", Value: permanentResources["accessTags"], DataType: "list(string)"},
		{Name: "prefix", Value: options.Prefix, DataType: "string"},
		{Name: "app_config_crn", Value: permanentResources["app_config_crn"], DataType: "string"},
		{Name: "ibmcloud_resource_controller_api_endpoint", Value: "https://resource-controller.cloud.ibm.com", DataType: "string"},
	}
	err := options.RunSchematicUpgradeTest()
	if !options.UpgradeTestSkipped {
		assert.Nil(t, err, "This should not have errored")
	}
}
