import { forwardRef, useState, type ComponentPropsWithoutRef } from "react";
import type { Locale } from "../types";

export function FileIcon({ download = false }: { download?: boolean }) {
  return <svg aria-hidden="true" width="16" height="16" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round">
    <path d="M3 13v3a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-3"/>
    <path d={download ? "M10 2v10m-4-4 4 4 4-4" : "M10 13V3M6 7l4-4 4 4"}/>
  </svg>;
}

type Props = Omit<ComponentPropsWithoutRef<"input">, "type"> & { locale: Locale; filename?: string };

export const FilePicker = forwardRef<HTMLInputElement, Props>(function FilePicker({locale,filename,onChange,...props}, ref) {
  const [selected,setSelected] = useState("");
  const name = filename ?? selected;
  const csv = props.accept?.includes(".csv");
  const action = name ? locale === "ko" ? "다른 파일 선택" : locale === "ar" ? "اختيار ملف آخر" : "Choose another file"
    : locale === "ko" ? csv ? "CSV 선택" : "파일 선택" : locale === "ar" ? csv ? "اختيار CSV" : "اختيار ملف" : csv ? "Choose CSV" : "Choose file";
  return <span className="file-picker">
    <span className="file-trigger">
      <FileIcon/><span>{action}</span>
      <input {...props} ref={ref} type="file" onChange={event => {
        setSelected(event.currentTarget.files?.[0]?.name ?? "");
        onChange?.(event);
      }}/>
    </span>
    <bdi role="status" title={name}>{name}</bdi>
  </span>;
});
