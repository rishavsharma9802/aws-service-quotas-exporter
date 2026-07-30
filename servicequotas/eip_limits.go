package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ec2"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

type ElasticIPUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

func (c *ElasticIPUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	region := c.Region
	log.Printf("Checking Elastic IPs in region: %s", region)

	sess, err := session.NewSession(&aws.Config{Region: aws.String(region)})
	if err != nil {
		log.Printf("Failed to create session for region %s: %v", region, err)
		return usages, err
	}

	ec2Client := ec2.New(sess)

	// Describe Elastic IPs filtered by domain (VPC) and tag "Name=DDM-New-Envs"
	input := &ec2.DescribeAddressesInput{
		Filters: []*ec2.Filter{
			{
				Name:   aws.String("domain"),
				Values: []*string{aws.String("vpc")},
			},
			{
				Name:   aws.String("tag:Name"),
				Values: []*string{aws.String("DDM-New-Envs")},
			},
		},
	}

	result, err := ec2Client.DescribeAddresses(input)
	if err != nil {
		log.Printf("Failed to list Elastic IPs in region %s: %v", region, err)
		return usages, err
	}

	var totalAssociated, totalUnassociated int

	// Count associated and unassociated Elastic IPs
	for _, address := range result.Addresses {
		if address.AssociationId != nil {
			totalAssociated++
		} else {
			totalUnassociated++
		}
	}

	log.Printf("Total Associated Elastic IPs: %d", totalAssociated)
	log.Printf("Total Unassociated Elastic IPs: %d", totalUnassociated)

	// Fetch the Elastic IP quota
	quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("ec2"),
		QuotaCode:   aws.String("L-0263D0A3"), // Elastic IP quota code
	})
	if err != nil {
		log.Printf("Failed to fetch quota for Elastic IPs: %v", err)
		return usages, err
	}

	quotaValue := *quotaResp.Quota.Value
	log.Printf("Elastic IP quota: %.0f", quotaValue)

	// Store the data in the usage struct
	usages = append(usages, QuotaUsage{
		Name:        "elastic_ip_limit",
		Description: "Maximum number of Elastic IPs allowed",
		Quota:       quotaValue,
		Usage:       float64(totalAssociated + totalUnassociated),
	})

	usages = append(usages, QuotaUsage{
		Name:        "elastic_ip_associated",
		Description: "Number of associated Elastic IPs",
		Quota:       quotaValue,
		Usage:       float64(totalAssociated),
	})

	usages = append(usages, QuotaUsage{
		Name:        "elastic_ip_unassociated",
		Description: "Number of unassociated Elastic IPs",
		Quota:       quotaValue,
		Usage:       float64(totalUnassociated),
	})

	return usages, nil
}

func NewElasticIPUsageCheck(sess *session.Session, region string) *ElasticIPUsageCheck {
	return &ElasticIPUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region,
	}
}
