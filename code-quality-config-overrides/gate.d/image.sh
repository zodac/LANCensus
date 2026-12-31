# shellcheck shell=bash
# The image as it is released. Both steps build it under a tag of their own, as they run at the same time: whichever comes second takes the
# layers of the first.

add_step image "Builds the image, scans it, checks its size and starts it"
add_step browser "The image in a real browser, on a network with no internet access"

step_image() {
    docker build -t lancensus:gate .
    .github/scripts/test_image.sh lancensus:gate
    scan_image lancensus:gate
}

step_browser() {
    docker build --quiet -t lancensus:gate-browser .
    .github/scripts/test_browser.sh lancensus:gate-browser
}
