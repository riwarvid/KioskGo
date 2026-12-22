#!/usr/bin/env python3
"""Små manuella releasesteg. Skapar ingen infrastruktur; Terraform gör det först."""

import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def run(command, *, capture=False, input_text=None):

    return subprocess.run(
        command, cwd=ROOT, text=True, input=input_text,
        stdout=subprocess.PIPE if capture else None, check=True,
    ).stdout


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--profile", default=os.environ.get("AWS_PROFILE", "kioskgo"))
    commands = parser.add_subparsers(dest="command", required=True)
    image = commands.add_parser("image", help="Bygg ARM64, publicera i ECR och spara bildens digest lokalt")
    image.add_argument("--tag", required=True, help="Ny unik tagg, exempelvis release-20261008-1")
    commands.add_parser("migrate", help="Kör ECS-engångstask och kräv exit code 0")
    commands.add_parser("frontend", help="Bygg React, publicera i S3 och invalidera HTML i CloudFront")
    commands.add_parser("cognito-check", help="Kontrollera callback och sign-out utan att ändra poolen")
    args = parser.parse_args()
    os.environ["AWS_PROFILE"] = args.profile

    def aws(*arguments):
        return run(["aws", *arguments, "--profile", args.profile, "--region", "eu-north-1", "--no-cli-pager", "--output", "json"], capture=True)


    raw = json.loads(run(["terraform", "-chdir=infra", "output", "-json"], capture=True))
    outputs = {key: entry["value"] for key, entry in raw.items()}

    required = {"aws_account_id", "region"} | {
        "image": {"ecr_repository_url"},
        "migrate": {"deployment"},
        "frontend": {"frontend_bucket", "cloudfront_distribution_id", "website_url"},
        "cognito-check": {"website_url"},
    }[args.command]
    if not required.issubset(outputs):
        raise RuntimeError("Terraform-outputs saknas. Granska och genomför infrastrukturen först enligt docs/DRIFTSATTNING.md.")
    identity = json.loads(aws("sts", "get-caller-identity"))
    if identity["Account"] != outputs["aws_account_id"] or outputs["region"] != "eu-north-1":
        raise RuntimeError("AWS-profilen och Terraform-state gäller olika konto eller region.")

    if args.command == "image":
        if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}", args.tag):
            raise RuntimeError("Ogiltig Docker-tagg.")
        repository = outputs["ecr_repository_url"]
        registry = repository.split("/", 1)[0]
        image_name = repository + ":" + args.tag
        run(["docker", "build", "--platform", "linux/arm64", "-t", image_name, "backend"])

        password = run(["aws", "ecr", "get-login-password", "--profile", args.profile, "--region", "eu-north-1"], capture=True)
        run(["docker", "login", "--username", "AWS", "--password-stdin", registry], input_text=password)
        run(["docker", "push", image_name])
        details = json.loads(aws("ecr", "describe-images", "--repository-name", repository.split("/", 1)[1], "--image-ids", "imageTag=" + args.tag))
        digest = details["imageDetails"][0]["imageDigest"]

        destination = ROOT / "infra" / "image.auto.tfvars.json"
        if destination.exists() and set(json.loads(destination.read_text())) != {"api_image_digest"}:
            raise RuntimeError("image.auto.tfvars.json har andra inställningar och har bevarats.")
        with tempfile.NamedTemporaryFile(mode="w", dir=destination.parent, delete=False) as temporary:
            json.dump({"api_image_digest": digest}, temporary, indent=2)
            temporary.write("\n")
            temporary_name = temporary.name
        os.replace(temporary_name, destination)
        print("Bild publicerad. Digest sparad i infra/image.auto.tfvars.json:", digest)

    elif args.command == "migrate":
        if not outputs.get("api_image_digest"):
            raise RuntimeError("Publicera bilden och tillämpa dess digest i Terraform innan migreringstasken startas.")
        deployment = outputs["deployment"]
        network = json.dumps({"awsvpcConfiguration": {
            "subnets": deployment["public_subnet_ids"],
            "securityGroups": [deployment["security_group_id"]],
            "assignPublicIp": "ENABLED",
        }})
        result = json.loads(aws("ecs", "run-task", "--cluster", deployment["cluster"], "--task-definition", deployment["migration_task"], "--launch-type", "FARGATE", "--platform-version", "1.4.0", "--network-configuration", network, "--count", "1", "--started-by", "kioskgo-migration"))
        if result.get("failures") or len(result.get("tasks", [])) != 1:
            raise RuntimeError("ECS kunde inte starta migreringstasken. Kontrollera ECS och CloudWatch.")
        task = result["tasks"][0]["taskArn"]
        print("Väntar på migreringstask:", task, flush=True)
        aws("ecs", "wait", "tasks-stopped", "--cluster", deployment["cluster"], "--tasks", task)
        result = json.loads(aws("ecs", "describe-tasks", "--cluster", deployment["cluster"], "--tasks", task))
        containers = result["tasks"][0].get("containers", [])
        if len(containers) != 1 or containers[0].get("exitCode") != 0:
            raise RuntimeError("Migreringstasken lyckades inte. Starta inte API:t; kontrollera CloudWatch-loggarna.")
        print("Migreringen lyckades med exit code 0.")

    elif args.command == "frontend":
        run(["npm", "--prefix", "frontend", "run", "build"])
        bucket = "s3://" + outputs["frontend_bucket"]

        aws("s3", "sync", "frontend/dist/assets/", bucket + "/assets/", "--cache-control", "public,max-age=31536000,immutable")
        aws("s3", "sync", "frontend/dist/", bucket + "/", "--exclude", "index.html", "--exclude", "assets/*", "--cache-control", "public,max-age=3600")

        aws("s3", "cp", "frontend/dist/index.html", bucket + "/index.html", "--cache-control", "no-cache", "--content-type", "text/html")
        aws("cloudfront", "create-invalidation", "--distribution-id", outputs["cloudfront_distribution_id"], "--paths", "/", "/index.html")
        print("React publicerad:", outputs["website_url"])

    elif args.command == "cognito-check":

        client = json.loads(aws("cognito-idp", "describe-user-pool-client", "--user-pool-id", "eu-north-1_m6gbYwhSf", "--client-id", "5muh0l2650p1pushff949ifek", "--query", "UserPoolClient.{Callbacks:CallbackURLs,Logout:LogoutURLs}"))
        callback = outputs["website_url"] + "/"
        if callback not in (client.get("Callbacks") or []) or callback not in (client.get("Logout") or []):
            raise RuntimeError("Lägg till denna callback- och sign-out-adress i Cognito-klienten, behåll localhost: " + callback)
        print("Cognito tillåter callback och sign-out:", callback)


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, subprocess.CalledProcessError, KeyError, ValueError, OSError) as error:
        print("Avbrutet:", error, file=sys.stderr)
        sys.exit(1)
