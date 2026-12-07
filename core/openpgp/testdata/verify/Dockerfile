# The verifiers of TestVerify: gpgv, which apt runs on Ubuntu, sqv, which apt runs on Debian trixie, and gpg, to
# show keys. They're installed when the image is built, so that running the test needs no further network.
FROM debian:trixie-slim

RUN apt-get update \
	&& DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends gpgv gnupg sqv \
	&& rm -rf /var/lib/apt/lists/*

COPY verify.sh /verify.sh
ENTRYPOINT ["sh", "/verify.sh"]
