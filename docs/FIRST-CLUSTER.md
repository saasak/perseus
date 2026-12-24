# Your first Perseus cluster

Start with a fresh 64-bit Linux server. If it already runs uncloud, [start here instead](IAM.md#existing-uncloud-cluster).

## 1. Point a domain at the server

For this example, point `iam.lab.example.com` at the server’s public IP and forward TCP ports 80 and 443 to it. You’ll need SSH access as root or a user with passwordless sudo.

## 2. Install pk on your laptop

You’ll need Git, Make and Go 1.27.5 or newer. If you already have the repo, run the last three commands from its root.

```sh
git clone https://github.com/saasak/perseus.git
cd perseus
make build
export PATH="$HOME/.local/bin:$PATH"
pk perseus doctor
```

## 3. Create the cluster

Here, `lab` is the cluster nickname and `lab-01` is its first machine. Replace the SSH address and base domain with yours.

```sh
pk -c lab perseus init ubuntu@203.0.113.10 lab-01 lab.example.com
```

Review the IAM and Caddy deployment plans. If asked to reset an existing machine, stop and [check the installation](IAM.md#existing-uncloud-cluster).

When `pk` asks for your email, enter the address you’ll use to sign in. Type a password of 12–128 characters twice. This first operator is the administrator.

Sign in at `https://iam.lab.example.com`. An empty **My apps** page is normal.

If you closed the terminal at the password prompt, finish with `pk -c lab perseus admin bootstrap admin@example.com`. Don’t repeat `init`.

## 4. Protect an app

Sites are public by default. To keep an app private, protect its hostname before publishing it. Grant yourself access too, even as the administrator.

```sh
pk -c lab perseus protect stats.lab.example.com
pk -c lab perseus admin grant admin@example.com stats.lab.example.com
```

To make it public again, run

```sh
pk -c lab perseus allow stats.lab.example.com
```

IAM keeps your grants when you run `allow`. Run `protect` again to require them. If you grouped several hostnames under one service, both commands affect them all.

## 5. Back up IAM

Save a copy on your laptop. Choose a new filename each time.

```sh
pk -c lab perseus backup lab-iam.pk
```

The file contains password hashes and operator details. Keep it on encrypted storage. See [how to restore IAM](IAM.md#back-up-and-restore-iam).
