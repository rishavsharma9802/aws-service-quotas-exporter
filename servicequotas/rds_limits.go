package servicequotas

import (
	"log"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/rds"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

type RDSUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

// retryWithBackoff handles AWS API throttling errors with exponential backoff
func retryWithBackoff(attempts int, fn func() error) error {
	for i := 0; i < attempts; i++ {
		err := fn()
		if err == nil {
			return nil
		}
		if awsErr, ok := err.(awserr.Error); ok && awsErr.Code() == "Throttling" {
			waitTime := time.Duration((i+1)*2) * time.Second
			log.Printf("Throttling error: Rate exceeded. Retrying in %v...", waitTime)
			time.Sleep(waitTime)
			continue
		}
		return err
	}
	return nil
}

func (c *RDSUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	region := c.Region
	log.Printf("Checking RDS resources in region: %s", region)

	sess, err := session.NewSession(&aws.Config{Region: aws.String(region)})
	if err != nil {
		log.Printf("Failed to create session for region %s: %v", region, err)
		return usages, err
	}

	rdsClient := rds.New(sess)

	// Fetch total RDS Instances with retry
	var totalInstances int
	err = retryWithBackoff(5, func() error {
		output, err := rdsClient.DescribeDBInstances(&rds.DescribeDBInstancesInput{})
		if err != nil {
			log.Printf("Failed to list RDS instances: %v", err)
			return err
		}
		totalInstances = len(output.DBInstances)
		//log.Printf("Total RDS Instances: %d", totalInstances)
		return nil
	})
	if err != nil {
		return usages, err
	}

	// Fetch total RDS Clusters with retry
	var totalClusters int
	err = retryWithBackoff(5, func() error {
		output, err := rdsClient.DescribeDBClusters(&rds.DescribeDBClustersInput{})
		if err != nil {
			log.Printf("Failed to list RDS clusters: %v", err)
			return err
		}
		totalClusters = len(output.DBClusters)
		//log.Printf("Total RDS Clusters: %d", totalClusters)
		return nil
	})
	if err != nil {
		return usages, err
	}

	// Fetch total RDS DB Cluster Parameter Groups with retry
	var totalClusterParamGroups int
	err = retryWithBackoff(5, func() error {
		output, err := rdsClient.DescribeDBClusterParameterGroups(&rds.DescribeDBClusterParameterGroupsInput{})
		if err != nil {
			log.Printf("Failed to list RDS cluster parameter groups: %v", err)
			return err
		}
		totalClusterParamGroups = len(output.DBClusterParameterGroups)
		//log.Printf("Total RDS Cluster Parameter Groups: %d", totalClusterParamGroups)
		return nil
	})
	if err != nil {
		return usages, err
	}

	// Fetch total RDS DB Parameter Groups with retry
	var totalParamGroups int
	err = retryWithBackoff(5, func() error {
		output, err := rdsClient.DescribeDBParameterGroups(&rds.DescribeDBParameterGroupsInput{})
		if err != nil {
			log.Printf("Failed to list RDS parameter groups: %v", err)
			return err
		}
		totalParamGroups = len(output.DBParameterGroups)
		//log.Printf("Total RDS Parameter Groups: %d", totalParamGroups)
		return nil
	})
	if err != nil {
		return usages, err
	}

	// Fetch total RDS Subnet Groups with retry
	var totalSubnetGroups int
	err = retryWithBackoff(5, func() error {
		output, err := rdsClient.DescribeDBSubnetGroups(&rds.DescribeDBSubnetGroupsInput{})
		if err != nil {
			log.Printf("Failed to list RDS subnet groups: %v", err)
			return err
		}
		totalSubnetGroups = len(output.DBSubnetGroups)
		//log.Printf("Total RDS Subnet Groups: %d", totalSubnetGroups)
		return nil
	})
	if err != nil {
		return usages, err
	}

	// Define quota codes
	quotas := map[string]string{
		"rds_instances":            "L-7B6409FD",
		"rds_clusters":             "L-952B80B8",
		"rds_cluster_param_groups": "L-E4C808A8",
		"rds_param_groups":         "L-DE55804A",
		"rds_subnet_groups":        "L-48C6BF61",
	}

	// Fetch quotas with retry
	for name, quotaCode := range quotas {
		var quotaValue float64
		err := retryWithBackoff(5, func() error {
			quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
				ServiceCode: aws.String("rds"),
				QuotaCode:   aws.String(quotaCode),
			})
			if err != nil {
				log.Printf("Failed to fetch quota for %s: %v", name, err)
				return err
			}
			quotaValue = *quotaResp.Quota.Value
			return nil
		})
		if err != nil {
			continue // Skip quota if error occurs
		}

		var usageValue float64
		switch name {
		case "rds_instances":
			usageValue = float64(totalInstances)
		case "rds_clusters":
			usageValue = float64(totalClusters)
		case "rds_cluster_param_groups":
			usageValue = float64(totalClusterParamGroups)
		case "rds_param_groups":
			usageValue = float64(totalParamGroups)
		case "rds_subnet_groups":
			usageValue = float64(totalSubnetGroups)
		}

		log.Printf("Quota for %s: %.0f, Used: %.0f", name, quotaValue, usageValue)

		usages = append(usages, QuotaUsage{
			Name:        name,
			Description: "AWS RDS " + name,
			Quota:       quotaValue,
			Usage:       usageValue,
		})
	}

	return usages, nil
}

func NewRDSUsageCheck(sess *session.Session, region string) *RDSUsageCheck {
	return &RDSUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region,
	}
}
