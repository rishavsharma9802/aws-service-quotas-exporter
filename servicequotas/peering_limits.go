package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ec2"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

type VPCPeeringUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

func (c *VPCPeeringUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	region := c.Region
	log.Printf("Checking VPC Peering Connections in region: %s", region)

	sess, err := session.NewSession(&aws.Config{Region: aws.String(region)})
	if err != nil {
		log.Printf("Failed to create session for region %s: %v", region, err)
		return usages, err
	}

	ec2Client := ec2.New(sess)

	// Describe VPC Peering Connections
	input := &ec2.DescribeVpcPeeringConnectionsInput{}

	result, err := ec2Client.DescribeVpcPeeringConnections(input)
	if err != nil {
		log.Printf("Failed to list VPC Peering Connections in region %s: %v", region, err)
		return usages, err
	}

	totalVpcPeerings := len(result.VpcPeeringConnections)
	log.Printf("Total VPC Peering Connections in use: %d", totalVpcPeerings)

	// Fetch the VPC Peering Connection quota
	quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("vpc"),
		QuotaCode:   aws.String("L-7E9ECCDB"), // AWS quota code for VPC Peering Connections
	})
	if err != nil {
		log.Printf("Failed to fetch quota for VPC Peering Connections: %v", err)
		return usages, err
	}

	quotaValue := *quotaResp.Quota.Value
	log.Printf("VPC Peering Connection quota limit: %.0f", quotaValue)

	// Store the data in the usage struct
	usages = append(usages, QuotaUsage{
		Name:        "vpc_peering_used",
		Description: "Total VPC Peering Connections in use",
		Quota:       quotaValue,
		Usage:       float64(totalVpcPeerings),
	})

	usages = append(usages, QuotaUsage{
		Name:        "vpc_peering_limit",
		Description: "Maximum number of VPC Peering Connections allowed",
		Quota:       quotaValue,
		Usage:       quotaValue,
	})

	return usages, nil
}

func NewVPCPeeringUsageCheck(sess *session.Session, region string) *VPCPeeringUsageCheck {
	return &VPCPeeringUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region,
	}
}
