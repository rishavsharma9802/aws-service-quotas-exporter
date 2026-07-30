package main

import (
	"fmt"
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/networkfirewall"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

// Fetch Network Firewall quota
func fetchNetworkFirewallQuota(sqClient *servicequotas.ServiceQuotas) {
	input := &servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("network-firewall"),
		QuotaCode:   aws.String("L-DE163D32"), // Correct Quota Code for Firewalls
	}

	resp, err := sqClient.GetServiceQuota(input)
	if err != nil {
		log.Fatalf("Failed to get firewall quota: %v", err)
	}

	fmt.Printf("Applied Network Firewall Quota: %.0f\n", *resp.Quota.Value)
}

// Fetch the currently deployed firewalls
func fetchCurrentUsedFirewalls(nfwClient *networkfirewall.NetworkFirewall) {
	var firewalls []*networkfirewall.FirewallMetadata

	err := nfwClient.ListFirewallsPages(&networkfirewall.ListFirewallsInput{},
		func(page *networkfirewall.ListFirewallsOutput, lastPage bool) bool {
			firewalls = append(firewalls, page.Firewalls...)
			return !lastPage
		})
	if err != nil {
		log.Fatalf("Failed to list network firewalls: %v", err)
	}

	fmt.Printf("Currently Used Firewalls: %d\n", len(firewalls))
}

func main() {
	region := "ap-south-1" // Change this based on your requirement

	// Create AWS Session
	sess, err := session.NewSession(&aws.Config{Region: aws.String(region)})
	if err != nil {
		log.Fatalf("Failed to create AWS session: %v", err)
	}

	// Initialize AWS clients for Service Quotas and Network Firewall
	sqClient := servicequotas.New(sess)
	nfwClient := networkfirewall.New(sess)

	// Fetch Firewall Quota and Used Firewalls
	fetchNetworkFirewallQuota(sqClient)
	fetchCurrentUsedFirewalls(nfwClient)
}
