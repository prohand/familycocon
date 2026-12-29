# Composants tiers

| Composant | Version | Licence | Où |
|---|---|---|---|
| htmx | 2.0.11 | 0BSD (Zero-Clause BSD) | `web/statique/js/htmx.min.js` |
| Nunito (police) | variable, latin | SIL Open Font License 1.1 | `web/statique/fonts/` (`OFL.txt`) |
| modernc.org/sqlite | voir go.mod | BSD-3-Clause | dépendance Go |
| golang.org/x/crypto | voir go.mod | BSD-3-Clause | dépendance Go |
| rsc.io/qr | v0.2.0 | BSD-3-Clause | dépendance Go (QR code de la double authentification) |
| Tesseract.js | 7.0.0 | Apache-2.0 | `web/ocr/v7/tesseract.min.js.gz`, `worker.min.js.gz` (`web/ocr/LICENCE-tesseract.js.txt`, `LICENCE-composants.txt`) |
| tesseract.js-core (Tesseract, Leptonica…, en WebAssembly) | 7.0.0 | Apache-2.0 | `web/ocr/v7/tesseract-core-simd-lstm.*.gz` (`web/ocr/LICENCE-tesseract-core.txt`) |
| Modèle de langue français (tessdata, « best_int ») | @tesseract.js-data/fra 1.0.0 | Apache-2.0 (tessdata), paquet MIT | `web/ocr/v7/fra.traineddata.gz` |
| github.com/boombuler/barcode | voir go.mod | MIT | dépendance Go (codes PDF417 et Aztec des cartes de fidélité) |
| zxing-wasm (lecteur) | 3.1.9 | MIT | `web/ocr/zxing319/index.js.gz` (`web/ocr/LICENCE-zxing-wasm.txt`) |
| zxing-cpp (en WebAssembly, dans zxing-wasm) | voir zxing-wasm 3.1.9 | Apache-2.0 | `web/ocr/zxing319/zxing_reader.wasm.gz` (`web/ocr/LICENCE-zxing-cpp.txt`) |
| PDF.js (Mozilla, build « legacy ») | 6.5.438 | Apache-2.0 | `web/ocr/pdfjs65/pdf.min.mjs.gz`, `pdf.worker.min.mjs.gz` (`web/ocr/LICENCE-pdfjs.txt`) |
| Décodeurs d'images de PDF.js : OpenJPEG, JBIG2 (PDFium), qcms | voir PDF.js 6.5.438 | BSD-2-Clause, BSD-3-Clause, Apache-2.0, MIT | `web/ocr/pdfjs65/*.wasm.gz` (`web/ocr/LICENCE-pdfjs-wasm.txt`) |

Code repris de mirador-stack (même auteur, GPL-3.0) : indiqué en commentaire dans les fichiers concernés.
