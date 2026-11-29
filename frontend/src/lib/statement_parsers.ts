import type { TextItem } from "pdfjs-dist/types/src/display/api";

type TextItemWithPosition = TextItem & {
  x: number;
  y: number;
};

interface PdfRow {
  y: number;
  items: TextItemWithPosition[];
}

const WORD_SPACE_TOLERANCE = 0.5;

export function normalizeTableGrid(rows: unknown[][]): string[][] {
  const cleaned = rows
    .map((row) => row.map((cell) => (cell === null || cell === undefined ? "" : String(cell))))
    .filter((row) => row.some((c) => c.trim() !== ""));

  const maxLen = cleaned.reduce((m, r) => Math.max(m, r.length), 0);
  return cleaned.map((row) => {
    if (row.length >= maxLen) return row;
    return [...row, ...Array<string>(maxLen - row.length).fill("")];
  });
}

export async function parseSpreadsheetBuffer(buffer: ArrayBuffer): Promise<string[][]> {
  const XLSX = await import("xlsx");
  try {
    const workbook = XLSX.read(buffer, { type: "array" });
    const firstSheet = workbook.SheetNames[0];
    if (!firstSheet) return [];
    const rows = XLSX.utils.sheet_to_json<unknown[]>(workbook.Sheets[firstSheet], {
      header: 1,
      blankrows: false,
      rawNumbers: false,
      defval: ""
    });
    return normalizeTableGrid(rows);
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err);
    if (/password-protected/i.test(msg)) {
      const password = window.prompt(
        "Please enter the password to open this Excel file. Press Cancel to abort."
      );
      if (password === null) {
        throw new Error("Password required to open protected Excel statement.");
      }
      const xlsxPopulateModule = await import("xlsx-populate");
      const XlsxPopulate =
        (xlsxPopulateModule as unknown as { default?: typeof xlsxPopulateModule }).default ??
        xlsxPopulateModule;
      const workbook = await (
        XlsxPopulate as unknown as {
          fromDataAsync: (
            data: ArrayBuffer,
            opts: { password: string }
          ) => Promise<{
            sheet: (index: number) => { usedRange: () => { value: () => unknown[][] } } | undefined;
          }>;
        }
      ).fromDataAsync(buffer, { password });
      const sheet = workbook.sheet(0);
      if (!sheet) return [];
      const rawRows = sheet.usedRange().value();
      return normalizeTableGrid(rawRows);
    }
    throw err;
  }
}

let pdfjsPromise: Promise<typeof import("pdfjs-dist")> | null = null;

async function getPdfjs() {
  if (!pdfjsPromise) {
    pdfjsPromise = Promise.all([
      import("pdfjs-dist"),
      import("pdfjs-dist/build/pdf.worker.mjs?url")
    ]).then(([pdfjs, workerModule]) => {
      if (pdfjs.GlobalWorkerOptions) {
        pdfjs.GlobalWorkerOptions.workerSrc = workerModule.default;
      }
      return pdfjs;
    });
  }
  return pdfjsPromise;
}

function transformPoint(x: number, y: number, transform: number[]): [number, number] {
  const [a, b, c, d, e, f] = transform;
  return [x * a + y * c + e, x * b + y * d + f];
}

function makePdfRow(cells: TextItemWithPosition[]): string[] {
  const row: string[] = [];
  let lastCell: TextItemWithPosition | undefined;
  for (const cell of cells) {
    if (
      lastCell !== undefined &&
      Math.abs(cell.x - (lastCell.x + lastCell.width)) < WORD_SPACE_TOLERANCE
    ) {
      row[row.length - 1] += cell.str;
    } else {
      row.push(cell.str);
    }
    lastCell = cell;
  }
  return row;
}

export async function parsePDFBuffer(buffer: ArrayBuffer): Promise<string[][]> {
  const pdfjs = await getPdfjs();
  const loader = pdfjs.getDocument(buffer);
  loader.onPassword = (cb: (password: string) => void) => {
    const password = window.prompt(
      "Please enter the password to open this PDF file. Press Cancel to abort."
    );
    if (password === null) {
      throw new Error("Password required to open protected PDF statement.");
    }
    cb(password);
  };

  const doc = await loader.promise;
  const rows: PdfRow[] = [];
  let currentRow: PdfRow | undefined;

  for (let i = 0; i < doc.numPages; i++) {
    const page = await doc.getPage(i + 1);
    const text = await page.getTextContent();

    if (currentRow !== undefined) {
      rows.push(currentRow);
      currentRow = undefined;
    }

    const items: TextItemWithPosition[] = (text.items as TextItem[])
      .filter((item) => item.width > 0 && item.height > 0)
      .map((item) => {
        const [left, top] = transformPoint(0, 0, item.transform);
        return { ...item, x: left, y: top };
      });

    if (items.length === 0) continue;

    const minHeight = Math.max(Math.min(...items.map((item) => item.height)), 0.001);
    const yTolerance = minHeight / 2;

    items.sort((a, b) => {
      if (a.y >= b.y + yTolerance) return -1;
      if (a.y < b.y - yTolerance) return 1;
      if (a.x < b.x) return -1;
      if (a.x > b.x) return 1;
      return 0;
    });

    for (const item of items) {
      if (
        currentRow === undefined ||
        item.y < currentRow.y - yTolerance ||
        item.y >= currentRow.y + yTolerance
      ) {
        if (currentRow !== undefined) {
          rows.push(currentRow);
        }
        currentRow = { y: item.y, items: [item] };
      } else {
        currentRow.items.push(item);
      }
    }
  }

  if (currentRow !== undefined) {
    rows.push(currentRow);
  }

  return normalizeTableGrid(rows.map((r) => makePdfRow(r.items)));
}
