package servicequotas

import (
	"log"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/kinesis"
	"github.com/aws/aws-sdk-go/service/servicequotas"
)

type KinesisShardsUsageCheck struct {
	session             *session.Session
	serviceQuotasClient *servicequotas.ServiceQuotas
	Region              string
}

func (c *KinesisShardsUsageCheck) Usage() ([]QuotaUsage, error) {
	var usages []QuotaUsage
	sess, err := session.NewSession(&aws.Config{Region: aws.String(c.Region)})
	if err != nil {
		log.Printf("❌ Failed to create AWS session for region %s: %v", c.Region, err)
		return usages, err
	}

	kinesisClient := kinesis.New(sess)
	var totalShards int64

	// List all Kinesis streams
	listStreamsOutput, err := kinesisClient.ListStreams(&kinesis.ListStreamsInput{})
	if err != nil {
		log.Printf("❌ Failed to list Kinesis streams in region %s: %v", c.Region, err)
		return usages, err
	}

	// Iterate through each stream and count the shards
	for _, streamName := range listStreamsOutput.StreamNames {
		shardCount := int64(0)
		var nextToken *string
		for {
			listShardsOutput, err := kinesisClient.ListShards(&kinesis.ListShardsInput{
				StreamName: streamName,
				NextToken:  nextToken,
			})
			if err != nil {
				log.Printf("⚠️ Failed to list shards for stream %s: %v", *streamName, err)
				break
			}

			shardCount += int64(len(listShardsOutput.Shards))

			if listShardsOutput.NextToken == nil {
				break
			}
			nextToken = listShardsOutput.NextToken
		}
		totalShards += shardCount
	}

	log.Printf("✅ Total Kinesis shards in region %s: %d", c.Region, totalShards)

	// Fetch the applied quota for Kinesis shards
	quotaResp, err := c.serviceQuotasClient.GetServiceQuota(&servicequotas.GetServiceQuotaInput{
		ServiceCode: aws.String("kinesis"),
		QuotaCode:   aws.String("L-0918CF54"), // Kinesis Shards Quota Code
	})
	if err != nil {
		log.Printf("⚠️ Failed to fetch applied quota for Kinesis shards: %v", err)
		return usages, err
	}

	quotaValue := *quotaResp.Quota.Value
	log.Printf("🔹 Applied quota for Kinesis shards: %.0f", quotaValue)

	usages = append(usages, QuotaUsage{
		Name:        "kinesis_shards",
		Description: "Maximum number of Kinesis shards allowed.",
		Quota:       quotaValue,
		Usage:       float64(totalShards),
	})

	return usages, nil
}

func NewKinesisShardsUsageCheck(sess *session.Session, region string) *KinesisShardsUsageCheck {
	return &KinesisShardsUsageCheck{
		session:             sess,
		serviceQuotasClient: servicequotas.New(sess),
		Region:              region,
	}
}
