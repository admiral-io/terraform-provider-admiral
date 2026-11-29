package provider

import (
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/admiral-io/terraform-provider-admiral/internal/admiraltest"
)

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"admiral": providerserver.NewProtocol6WithError(New("test")()),
}

// testEnv runs a test case against the in-memory admiraltest fake, or, with
// TF_ACC and ADMIRAL_API_KEY set, against the real API those name.
type testEnv struct {
	fake     *admiraltest.Server
	provider string
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()

	if os.Getenv(resource.EnvTfAcc) != "" && os.Getenv(envAPIKey) != "" {
		return testEnv{}
	}

	fake := admiraltest.Start(t)
	t.Setenv(envServer, fake.Addr)
	t.Setenv(envAPIKey, admiraltest.APIKey())

	return testEnv{
		fake: fake,
		provider: `
provider "admiral" {
  plaintext = true
}
`,
	}
}

func (e testEnv) config(body string) string {
	return e.provider + body
}

func (e testEnv) run(t *testing.T, tc resource.TestCase) {
	t.Helper()

	tc.ProtoV6ProviderFactories = testAccProtoV6ProviderFactories

	if e.fake == nil {
		resource.Test(t, tc)
		return
	}

	resource.UnitTest(t, tc)
}

// requireFake skips a test whose claim is about what the provider sends,
// which only the fake records.
func (e testEnv) requireFake(t *testing.T) {
	t.Helper()

	if e.fake == nil {
		t.Skip("asserts on recorded requests; runs against admiraltest only")
	}
}

var (
	projectUID     = regexp.MustCompile(`^prj-[0-9a-z]{12}$`)
	environmentUID = regexp.MustCompile(`^env-[0-9a-z]{12}$`)
)

// captureID stores a resource's id so a later step can compare it.
func captureID(resourceName string, into *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if ok {
			*into = rs.Primary.ID
		}

		return nil
	}
}

// idEquals checks a resource's id against one captured in an earlier step,
// read when the check runs.
func idEquals(resourceName string, want *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		return resource.TestCheckResourceAttr(resourceName, "id", *want)(s)
	}
}
