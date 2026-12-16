# Tesseract's Vietnamese model for paperless's OCR, to be mounted into its pod as an image volume (apps/paperless.yaml,
# once master has built it): the paperless image has only English, German, French, Italian and Spanish, and
# PAPERLESS_OCR_LANGUAGES would apt-get the rest at every start, as root, from the internet, which its namespace
# cannot reach. Built by .github/workflows/tessdata-image.yaml on master (docs/how-to/operate/supply-chain.md)
FROM scratch
LABEL org.opencontainers.image.source=https://github.com/tesseract-ocr/tessdata_fast \
      org.opencontainers.image.licenses=Apache-2.0
# tessdata_fast, the model Debian's tesseract-ocr-vie packages, at a pinned commit; Apache-2.0, its licence beside it.
# Readable by everyone: paperless runs Tesseract as its own user, not root
ADD --chmod=0444 --checksum=sha256:79df64caf7bcfb2a27df5042ecb6121e196eada34da774956995747636d5bfa1 \
    https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/87416418657359cb625c412a48b6e1d6d41c29bd/vie.traineddata /vie.traineddata
ADD --chmod=0444 --checksum=sha256:cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30 \
    https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/87416418657359cb625c412a48b6e1d6d41c29bd/LICENSE /LICENSE
# Nothing runs from it (only files, mounted read-only); a user none the less, as every image here names one
USER 65534:65534
