# Your first Perseus cluster

Start with a fresh 64-bit Linux server. If it already runs uncloud, [start here instead](IAM.md#existing-uncloud-cluster).

## 1. Point a domain at the server

For this example, point `iam.lab.example.com` at the server’s public IP and forward TCP ports 80 and 443 to it. You’ll need SSH access as root or a user with passwordless sudo.

## 2. Install pk on your laptop

You’ll need Git, Make and Go 1.26 or newer. If you already have the repo, run the last three commands from its root.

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

Review the prompts for IAM and Caddy. If asked to reset an existing machine, stop. [Resume setup](IAM.md#existing-uncloud-cluster) without running `init` again.

## 4. Create your first operator

Use your email as the username. Run this block in Bash or zsh and enter a password of 12–128 characters at the hidden prompt.

```sh
(
  set +x
  printf 'Password: ' >&2
  IFS= read -rs pk_secret </dev/tty || exit 1
  printf '\n' >&2
  printf '%s\n' "$pk_secret" | pk -c lab perseus admin bootstrap admin@example.com
)
```

Sign in at `https://iam.lab.example.com`. This first account is the cluster administrator. An empty **My apps** page is normal.

## 5. Protect an app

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

If an older IAM image returns `Unknown service`, use `pk -c lab perseus admin register-protected stats stats.lab.example.com` and use `stats` for grants, `allow` and `protect`.
