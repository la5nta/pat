#!/usr/bin/env bash
set -e

cd "$(dirname "$0")/.."

VERSION=$(grep "Version =" internal/buildinfo/VERSION.go | cut -d '"' -f2)
ARCH=$(go env GOARCH)
case "$ARCH" in
	amd64) HOST_ARCH=x86_64 ;;
	*) HOST_ARCH="$ARCH" ;;
esac

if ! command -v pkgbuild >/dev/null 2>&1 || ! command -v productbuild >/dev/null 2>&1; then
	echo "pkgbuild and productbuild are required to build the macOS installer package." >&2
	exit 1
fi

WORK=$(mktemp -d "${TMPDIR:-/tmp}/pat-pkg.XXXXXX")
trap 'rm -rf "$WORK"' EXIT

echo "Generating macOS installer package..."
mkdir -p "$WORK/root/usr/local/bin" "$WORK/root/usr/local/share/man/man1" "$WORK/packages" "$WORK/resources"
install -m 0755 pat "$WORK/root/usr/local/bin/pat"
install -m 0644 man/pat.1 man/pat-configure.1 "$WORK/root/usr/local/share/man/man1/"
xattr -cr "$WORK/root"

# productbuild only embeds resources referenced directly by the
# distribution, so this placeholder is replaced with Pat-Welcome.rtfd below.
install -m 0644 osx/Pat-Info.rtfd/TXT.rtf "$WORK/resources/readme.rtf"
# Installer's plain-text license view preserves source line breaks, so
# unwrap the paragraphs to let it wrap the text to the window width.
awk 'BEGIN { RS = ""; ORS = "\n\n" } { gsub(/\n/, " "); print }' LICENSE > "$WORK/resources/LICENSE"
chmod 0644 "$WORK/resources/LICENSE"
printf '<html></html>\n' > "$WORK/resources/welcome.html"

sed -e "s/@VERSION@/${VERSION}/g" -e "s/@HOST_ARCH@/${HOST_ARCH}/g" \
	osx/Distribution.xml.in > "$WORK/Distribution.xml"

pkgbuild --root "$WORK/root" \
	--identifier io.getpat.pat \
	--version "$VERSION" \
	--install-location / \
	--ownership recommended \
	"$WORK/packages/pat-component.pkg"

productbuild --distribution "$WORK/Distribution.xml" \
	--resources "$WORK/resources" \
	--package-path "$WORK/packages" \
	"$WORK/pat-unsigned.pkg"

pkgutil --expand "$WORK/pat-unsigned.pkg" "$WORK/expanded"
sed -i '' 's|welcome\.html|Pat-Welcome.rtfd|' "$WORK/expanded/Distribution"
rm -f "$WORK/expanded/Resources/welcome.html"
mkdir -p "$WORK/expanded/Resources/Pat-Welcome.rtfd"
install -m 0644 osx/Pat-Welcome.rtfd/TXT.rtf "$WORK/expanded/Resources/Pat-Welcome.rtfd/TXT.rtf"
sips -z 256 181 web/src/static/pat_logo.png --out "$WORK/expanded/Resources/Pat-Welcome.rtfd/pat_logo.png" >/dev/null
chmod 0644 "$WORK/expanded/Resources/Pat-Welcome.rtfd/pat_logo.png"

OUT="pat_${VERSION}_darwin_${ARCH}_unsigned.pkg"
rm -f "$OUT"
pkgutil --flatten "$WORK/expanded" "$OUT"
