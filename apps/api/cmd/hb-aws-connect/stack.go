package main

import (
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
	"strings"
)

const region = "us-east-1"
const prefix = "focus"

type object = map[string]any

func query(account string) string {
	var contract struct{ Fields []struct{ Source string } }
	if json.Unmarshal(focus.Contract12(), &contract) != nil {
		panic("invalid embedded FOCUS contract")
	}
	seen := map[string]bool{}
	var cols []string
	for _, f := range contract.Fields {
		if f.Source != "" && !seen[f.Source] {
			cols = append(cols, f.Source)
			seen[f.Source] = true
		}
	}
	return "SELECT " + strings.Join(cols, ", ") + " FROM FOCUS_1_2_AWS WHERE SubAccountId = '" + account + "'"
}

func (a *agent) template() string {
	ref := func(name string) object { return object{"Ref": name} }
	sub := func(s string) object { return object{"Fn::Sub": s} }
	resource := func(kind string, props object) object { return object{"Type": "AWS::" + kind, "Properties": props} }
	policy := func(statements ...object) object { return object{"Version": "2012-10-17", "Statement": statements} }
	bucket := resource("S3::Bucket", object{
		"PublicAccessBlockConfiguration": object{"BlockPublicAcls": true, "IgnorePublicAcls": true, "BlockPublicPolicy": true, "RestrictPublicBuckets": true},
		"OwnershipControls":              object{"Rules": []object{{"ObjectOwnership": "BucketOwnerEnforced"}}},
		"BucketEncryption":               object{"ServerSideEncryptionConfiguration": []object{{"ServerSideEncryptionByDefault": object{"SSEAlgorithm": "AES256"}}}},
	})
	bucket["DeletionPolicy"] = "RetainExceptOnCreate"
	bucket["UpdateReplacePolicy"] = "Retain"
	bp := resource("S3::BucketPolicy", object{"Bucket": ref("Store"), "PolicyDocument": policy(object{
		"Effect": "Allow", "Principal": object{"Service": "bcm-data-exports.amazonaws.com"}, "Action": "s3:PutObject", "Resource": sub("${Store.Arn}/*"),
		"Condition": object{"StringEquals": object{"aws:SourceAccount": ref("AWS::AccountId")}, "ArnLike": object{"aws:SourceArn": sub("arn:aws:bcm-data-exports:us-east-1:${AWS::AccountId}:export/*")}},
	})})
	role := resource("IAM::Role", object{"AssumeRolePolicyDocument": policy(object{
		"Effect": "Allow", "Principal": object{"AWS": a.principal}, "Action": "sts:AssumeRole", "Condition": object{"StringEquals": object{"sts:ExternalId": ref("ReaderID")}},
	}), "Policies": []object{{"PolicyName": "ReadFocus", "PolicyDocument": policy(
		object{"Effect": "Allow", "Action": "s3:GetObject", "Resource": sub("${Store.Arn}/" + prefix + "/" + a.name + "/*")},
		object{"Effect": "Allow", "Action": "s3:ListBucket", "Resource": sub("${Store.Arn}")},
	)}}})
	export := resource("BCMDataExports::Export", object{"Export": object{
		"Name": a.name, "RefreshCadence": object{"Frequency": "SYNCHRONOUS"},
		"DataQuery": object{"QueryStatement": query(a.account), "TableConfigurations": object{"FOCUS_1_2_AWS": object{"TIME_GRANULARITY": "HOURLY"}}},
		"DestinationConfigurations": object{"S3Destination": object{"S3Bucket": ref("Store"), "S3Region": region, "S3Prefix": prefix, "S3OutputConfigurations": object{
			"OutputType": "CUSTOM", "Format": "TEXT_OR_CSV", "Compression": "GZIP", "Overwrite": "CREATE_NEW_REPORT",
		}}},
	}})
	export["DependsOn"] = "Delivery"
	data, err := json.Marshal(object{"AWSTemplateFormatVersion": "2010-09-09", "Parameters": object{"ReaderID": object{"Type": "String", "NoEcho": true}},
		"Resources": object{"Store": bucket, "Delivery": bp, "Reader": role, "Costs": export},
		"Outputs":   object{"Bucket": object{"Value": ref("Store")}, "Role": object{"Value": sub("${Reader.Arn}")}, "ExportArn": object{"Value": sub("${Costs.ExportArn}")}},
	})
	if err != nil {
		panic(err)
	}
	return string(data)
}
