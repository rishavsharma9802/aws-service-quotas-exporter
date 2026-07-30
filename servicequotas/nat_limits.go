package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ec2"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

type NATUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

// Usage fetches NAT Gateway quotas and current usage per AZ
func (c *NATUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	natPerAZ := make(map[string]int) // Map to track NAT counts per AZ

	log.Printf("Checking NAT Gateway usage in region: %s", c.Region)

	ec2Client := ec2.New(c.session)

	// Fetch NAT Gateways
	natOutput, err := ec2Client.DescribeNatGateways(&ec2.DescribeNatGatewaysInput{})
	if err != nil {
		log.Printf("❌ Failed to list NAT Gateways in region %s: %v", c.Region, err)
		return usages, err
	}

	// Get Subnet to Availability Zone mapping
	subnetAZMap := make(map[string]string)

	subnetOutput, err := ec2Client.DescribeSubnets(&ec2.DescribeSubnetsInput{})
	if err != nil {
		log.Printf("❌ Failed to list Subnets in region %s: %v", c.Region, err)
		return usages, err
	}
	for _, subnet := range subnetOutput.Subnets {
		subnetAZMap[*subnet.SubnetId] = *subnet.AvailabilityZone
	}

	// Count NAT Gateways per AZ
	for _, nat := range natOutput.NatGateways {
		if nat.SubnetId != nil {
			az := subnetAZMap[*nat.SubnetId]
			natPerAZ[az]++
		}
	}

	// Fetch NAT Gateway per AZ quota
	quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("vpc"),
		QuotaCode:   aws.String("L-FE5A380F"), // Quota for NAT Gateway per AZ
	})
	if err != nil {
		log.Printf("⚠️ Failed to fetch NAT Gateway quota: %v", err)
		return usages, err
	}

	quotaValue := *quotaResp.Quota.Value

	// Log and store usage per AZ
	for az, count := range natPerAZ {
		log.Printf("✅ NAT Gateway usage in %s: %d / %.0f", az, count, quotaValue)

		usages = append(usages, QuotaUsage{
			Name:        "nat_gateway_per_az",
			Description: "Maximum NAT Gateways per Availability Zone",
			Quota:       quotaValue,
			Usage:       float64(count),
		})
	}

	return usages, nil
}

// NewNATUsageCheck initializes a new NATUsageCheck instance
func NewNATUsageCheck(sess *session.Session, region string) *NATUsageCheck {
	return &NATUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region,
	}
}
