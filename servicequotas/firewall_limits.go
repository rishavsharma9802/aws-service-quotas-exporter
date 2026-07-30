package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/networkfirewall"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

// FirewallUsageCheck checks Network Firewall quota and usage
type FirewallUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

// Usage fetches the applied quota and current usage for Network Firewalls
func (c *FirewallUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	var totalFirewalls int

	region := c.Region // Use the region flag value
	log.Printf("Checking firewalls in region: %s", region)

	sess, err := session.NewSession(&aws.Config{Region: aws.String(region)})
	if err != nil {
		log.Printf("Failed to create session for region %s: %v", region, err)
		return usages, err
	}

	firewallClient := networkfirewall.New(sess)

	output, err := firewallClient.ListFirewalls(&networkfirewall.ListFirewallsInput{})
	if err != nil {
		log.Printf("Failed to list Network Firewalls in region %s: %v", region, err)
		return usages, err
	}

	totalFirewalls = len(output.Firewalls) // Update the count
	log.Printf("Successfully fetched %d firewalls in region %s", totalFirewalls, region)

	// Fetch the applied quota for Network Firewalls
	quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("network-firewall"),
		QuotaCode:   aws.String("L-DE163D32"),
	})
	if err != nil {
		log.Printf("Failed to fetch applied quota for Network Firewalls: %v", err)
		return usages, err
	}

	quotaValue := *quotaResp.Quota.Value
	log.Printf("Applied quota for Network Firewalls: %.0f", quotaValue)

	usages = append(usages, QuotaUsage{
		Name:        "network_firewall",
		Description: "Maximum number of Network Firewalls allowed.",
		Quota:       quotaValue,
		Usage:       float64(totalFirewalls),
	})

	return usages, nil
}

// NewFirewallUsageCheck creates a new instance
func NewFirewallUsageCheck(sess *session.Session, region string) *FirewallUsageCheck {
	return &FirewallUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region, // Ensure region is set
	}
}
