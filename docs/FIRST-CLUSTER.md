# Your first Perseus cluster

Start with a fresh 64-bit Linux server. If it already runs uncloud, [start here instead](IAM.md#existing-uncloud-cluster).

## 1. Point a domain at the server

For this example, point `iam.lab.example.com` at the server’s public IP and forward TCP ports 80 and 443 to it. You’ll need SSH access as root or a user with passwordless sudo.

## 2. Install pk on your laptop

Run these commands from any directory.

```sh
brew install saasak/tap/pk
pk --version
pk perseus doctor
```

Use the full formula name. Homebrew’s `pk` is a different program. If prompted, [review the formula](https://github.com/saasak/homebrew-tap/blob/main/Formula/pk.rb) and run `brew trust --formula saasak/tap/pk`, then retry the install.

Without Homebrew, download the [release](https://github.com/saasak/perseus/releases/latest) for your operating system and processor, verify it against `SHA256SUMS`, then extract `pk` into a directory on your PATH.

## 3. Create the cluster

Here, `lab` is the cluster nickname and `lab-01` is its first machine. Replace the SSH address and base domain with yours.

```sh
pk -c lab perseus init ubuntu@203.0.113.10 lab-01 lab.example.com
```

For [replicated IAM](IAM.md#global-iam), append `--global` to that command. The default keeps IAM on the first machine.

Review the IAM and Caddy deployment plans. If asked to reset an existing machine, stop and [check the installation](IAM.md#existing-uncloud-cluster).

When `pk` asks for your email, enter the address you’ll use to sign in. Type a password of 12–128 characters twice. This first operator is the administrator.

Sign in at `https://iam.lab.example.com`. Under **My apps**, choose **Add passkey** to save a passkey in Bitwarden or another provider. You can keep signing in with your password.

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
