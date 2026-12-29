package scanner

import "testing"

func TestAmazonTextract(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"node", map[string]string{
			"package.json": `{"dependencies":{"@aws-sdk/client-textract":"^3.1197.0"}}`,
			"detect.js": `import { TextractClient, DetectDocumentTextCommand } from "@aws-sdk/client-textract";
const client = new TextractClient({ region: "us-east-1" });
export async function detect(bucket, name) {
 const command = new DetectDocumentTextCommand({ Document: { S3Object: { Bucket: bucket, Name: name } } });
 const data = await client.send(command);
 return data.Blocks;
}`,
		}, TierCalled},
		{"python", map[string]string{"detect.py": "import boto3\nsession = boto3.Session()\nclient = session.client('textract', region_name='us-east-1')\n"}, TierCalled},
		{"python keyword", map[string]string{"detect.py": "import boto3\nclient = boto3.client(service_name='textract')\n"}, TierCalled},
		{"other AWS client", map[string]string{"app.py": "import boto3\nclient = boto3.client('s3')\n"}, ""},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			inv, _ := scanTree(t, tt.files)
			wantTiers(t, inv, map[string]string{"textract": tt.want})
		})
	}
}
