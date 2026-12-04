import {useEffect,useState} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {ArrowDownToLine,CheckCircle2,Printer,ShieldCheck,Upload} from 'lucide-react';
import {api,apiBase,token} from './services/api';
import type {Employee,Page} from './types';

const indicators=[
 {key:'learningEligible',label:'T · Pembelajaran eligible'},
 {key:'roleRange',label:'U · Ragam jabatan'},
 {key:'professionCount',label:'V · Jumlah unit'},
 {key:'assessment',label:'W · Hasil asesmen'},
 {key:'performance',label:'X · Nilai kinerja'},
 {key:'certificationEligible',label:'Y · Sertifikasi eligible'},
 {key:'attendance',label:'Z · Absensi'},
 {key:'disciplinary',label:'AA · Hukuman Disiplin Aktif'},
];
const reportSections=[
 {key:'summary',label:'Ringkasan KSA'},
 {key:'scores',label:'Nilai KSA seluruh pegawai'},
 {key:'indicators',label:'Rincian delapan indikator'},
 {key:'employee-details',label:'Data pendukung pegawai'},
 {key:'periods',label:'Riwayat periode'},
 {key:'quality',label:'Kualitas data'},
] as const;
type ReportSection=typeof reportSections[number]['key'];
const allSections=reportSections.map(section=>section.key);
const numberFormat=new Intl.NumberFormat('id-ID',{maximumFractionDigits:2});
const value=(input:unknown)=>input===null||input===undefined||input===''?'—':typeof input==='number'?numberFormat.format(input):String(input);
const arrayValue=(input:unknown)=>Array.isArray(input)?input.filter(Boolean).join(', '):value(input);

async function loadAllEmployees(){
 const first=await api<Page<Employee>>('/employees?page=1&limit=200&sort=name_asc');
 const pages=Math.ceil(first.total/200);
 const rest=await Promise.all(Array.from({length:pages-1},(_,index)=>api<Page<Employee>>(`/employees?page=${index+2}&limit=200&sort=name_asc`)));
 return [...first.data,...rest.flatMap(page=>page.data)];
}

function ReportTable({headers,rows}:{headers:string[];rows:unknown[][]}){
 return <div className="table-wrap report-table-wrap"><table><thead><tr>{headers.map(header=><th key={header}>{header}</th>)}</tr></thead><tbody>{rows.map((row,index)=><tr key={index}>{row.map((cell,column)=><td key={column}>{value(cell)}</td>)}</tr>)}</tbody></table>{!rows.length&&<div className="empty">Tidak ada data untuk dilaporkan.</div>}</div>;
}

export default function Reports({role}:{role:string}){
 const queryClient=useQueryClient();
 useEffect(()=>{document.body.classList.add('ksa-report-print');return()=>document.body.classList.remove('ksa-report-print')},[]);
 const [mode,setMode]=useState<'complete'|'custom'>('complete');
 const [selected,setSelected]=useState<ReportSection[]>(allSections);
 const [backupFile,setBackupFile]=useState<File|null>(null);
 const [confirmation,setConfirmation]=useState('');
 const [backupMessage,setBackupMessage]=useState('');
 const needs=(section:ReportSection)=>mode==='complete'||selected.includes(section);
 const summary=useQuery({queryKey:['overview'],queryFn:()=>api<any>('/dashboard/overview'),enabled:needs('summary')||needs('scores')});
 const employees=useQuery({queryKey:['employees','report','all'],queryFn:loadAllEmployees,enabled:needs('scores')||needs('indicators')||needs('employee-details')});
 const periods=useQuery({queryKey:['assessment-periods'],queryFn:()=>api<{data:any[]}>('/assessment-periods'),enabled:needs('periods')});
 const quality=useQuery({queryKey:['data-quality'],queryFn:()=>api<any>('/data-quality/summary'),enabled:needs('quality')});
 const downloadBackup=useMutation({mutationFn:async()=>{
  const response=await fetch(`${apiBase}/data/backup`,{headers:{Accept:'application/json',Authorization:`Bearer ${token()}`}});
  if(!response.ok){const payload=await response.json().catch(()=>null);throw new Error(payload?.error||`Cadangan gagal dibuat (${response.status}).`)}
  const blob=await response.blob();
  const disposition=response.headers.get('Content-Disposition')||'';
  const filename=disposition.match(/filename="?([^";]+)"?/i)?.[1]||`cadangan-database-ksa-${new Date().toISOString().slice(0,10)}.json`;
  const url=URL.createObjectURL(blob);const link=document.createElement('a');link.href=url;link.download=filename;document.body.appendChild(link);link.click();link.remove();window.setTimeout(()=>URL.revokeObjectURL(url),1000);
  return `Cadangan berhasil diunduh (${numberFormat.format(blob.size/1024)} KB). Simpan di lokasi yang aman.`;
 },onSuccess:setBackupMessage});
 const restore=useMutation({mutationFn:async()=>{
  if(!backupFile)throw new Error('Pilih file cadangan terlebih dahulu.');
  if(backupFile.size>256*1024*1024)throw new Error('Ukuran file cadangan melebihi batas 256 MB.');
  return api<{counts:Record<string,number>}>('/data/restore',{method:'POST',body:backupFile});
 },onSuccess:async()=>{
  setBackupFile(null);setConfirmation('');setBackupMessage('Database berhasil dipulihkan dari cadangan.');
  await queryClient.invalidateQueries();
 }});
 const data=employees.data||[];
 const selectedSummary=summary.data||{};
 const selectedQuality=quality.data||{};
 const activeSections=mode==='complete'?allSections:selected;
 const pending=(needs('summary')||needs('scores'))&&summary.isLoading|| (needs('scores')||needs('indicators')||needs('employee-details'))&&employees.isLoading||needs('periods')&&periods.isLoading||needs('quality')&&quality.isLoading;
 const errors=[summary,employees,periods,quality].filter((query,index)=>[
  needs('summary')||needs('scores'),
  needs('scores')||needs('indicators')||needs('employee-details'),
  needs('periods'),
  needs('quality'),
 ][index]&&query.isError);
 const toggleSection=(key:ReportSection)=>{
  setSelected(current=>current.includes(key)?current.filter(section=>section!==key):reportSections.map(section=>section.key).filter(section=>section===key||current.includes(section)));
 };
 const selectComplete=()=>{setMode('complete');setSelected(allSections)};
 const selectCustom=()=>setMode('custom');
 const reportDate=new Date().toLocaleDateString('id-ID',{dateStyle:'long'});
 const employeeRows=data;
 const category=selectedSummary.classification||{};
 const indicatorRows=(selectedQuality.indicators||[]).map((item:any)=>[item.label,item.valid,item.missing,item.invalid,`${value(item.coveragePercent)}%`,item.maximum]);
 const detailsRows=employeeRows.map(employee=>[
  employee.name,employee.nip,employee.position,employee.education,
  employee.assessmentAttended===true?'Pernah ikut':employee.assessmentAttended===false?'Tidak pernah ikut':'—',
  employee.assessmentDate,employee.assessment,
  arrayValue(employee.performanceRatings),arrayValue(employee.certificationItems?.length?employee.certificationItems:employee.certifications),
  employee.certStatus,employee.certEligibleCount,employee.note,
 ]);
 const indicatorReportRows=employeeRows.map(employee=>[employee.name,employee.nip,...indicators.map(indicator=>employee.indicators?.[indicator.key])]);
 const scoreRows=employeeRows.map(employee=>[employee.name,employee.nip,employee.position,employee.K,employee.S,employee.A,employee.final,employee.classification,employee.scoringComplete?'Lengkap':'Belum lengkap']);
 return <div className="reports-page">
  <div className="page-head"><div><h1>Laporan & Cadangan Data</h1><p>Cetak laporan lengkap atau susun laporan khusus dari data aktual Dasbor KSA.</p></div></div>
  <section className="panel report-controls">
   <div className="panel-head"><div><h2>Susun Laporan</h2><p>Laporan dapat dicetak atau disimpan sebagai PDF melalui dialog cetak browser.</p></div></div>
   <div className="report-mode-switch" role="group" aria-label="Jenis laporan">
    <button type="button" className={`btn ${mode==='complete'?'primary':'secondary'}`} aria-pressed={mode==='complete'} onClick={selectComplete}>Laporan Lengkap</button>
    <button type="button" className={`btn ${mode==='custom'?'primary':'secondary'}`} aria-pressed={mode==='custom'} onClick={selectCustom}>Laporan Custom</button>
   </div>
   {mode==='custom'&&<fieldset className="report-section-options"><legend>Pilih Bagian Laporan</legend>{reportSections.map(section=><label key={section.key}><input type="checkbox" checked={selected.includes(section.key)} onChange={()=>toggleSection(section.key)}/><span>{section.label}</span></label>)}</fieldset>}
   <div className="report-actions"><span>{mode==='complete'?'Semua bagian dipilih':`${selected.length} bagian dipilih`}</span><button type="button" className="btn primary" disabled={!activeSections.length||pending||errors.length>0} onClick={()=>window.print()}><Printer size={16}/>Cetak / Simpan PDF</button></div>
   {pending&&<div className="alert info">Menyiapkan data laporan…</div>}
   {errors.map((query,index)=><div className="alert error" role="alert" key={index}>{query.error instanceof Error?query.error.message:'Data laporan gagal dimuat.'}</div>)}
   {!activeSections.length&&<div className="alert warning" role="status">Pilih setidaknya satu bagian laporan.</div>}
  </section>
  <div className="report-sheet">
   <header className="report-title"><img src="/pln-indonesia-power.png" alt="PLN Indonesia Power"/><div><h2>Laporan Kinerja KSA</h2><p>Dasbor KSA · Dicetak {reportDate}</p></div></header>
   {activeSections.includes('summary')&&<section className="panel report-section"><h2>Ringkasan KSA</h2><div className="report-summary-grid"><div><small>Total Pegawai</small><b>{value(selectedSummary.totalEmployees)}</b></div><div><small>Skor Lengkap</small><b>{value(selectedSummary.scoredEmployees)}</b></div><div><small>Rerata Nilai Akhir</small><b>{value(selectedSummary.averageFinalScore)}</b></div><div><small>Rerata K / S / A</small><b>{value(selectedSummary.indicators?.K)} / {value(selectedSummary.indicators?.S)} / {value(selectedSummary.indicators?.A)}</b></div></div><ReportTable headers={['Klasifikasi','Jumlah Pegawai']} rows={['I','II','III'].map(key=>[`Kategori ${key}`,category[key]||0])}/></section>}
   {activeSections.includes('scores')&&<section className="panel report-section"><h2>Nilai KSA Seluruh Pegawai</h2><ReportTable headers={['Nama','NIP','Jabatan','K','S','A','Nilai Akhir','Kategori','Kelengkapan']} rows={scoreRows}/></section>}
   {activeSections.includes('indicators')&&<section className="panel report-section"><h2>Rincian Delapan Indikator</h2><ReportTable headers={['Nama','NIP',...indicators.map(item=>item.label)]} rows={indicatorReportRows}/></section>}
   {activeSections.includes('employee-details')&&<section className="panel report-section"><h2>Data Pendukung Pegawai</h2><ReportTable headers={['Nama','NIP','Jabatan','Pendidikan','Riwayat Asesmen','Tanggal Asesmen','Hasil Asesmen','Predikat Kinerja','Sertifikasi','Status Sertifikasi','Sertifikasi Eligible','Catatan']} rows={detailsRows}/></section>}
   {activeSections.includes('periods')&&<section className="panel report-section"><h2>Riwayat Periode</h2><ReportTable headers={['Periode','Tahun','Semester','Pegawai','Skor Lengkap','Rerata K','Rerata S','Rerata A','Nilai Akhir','Versi Kriteria']} rows={(periods.data?.data||[]).map((period:any)=>[period.label,period.year,period.semester,period.employeeCount,period.scoredCount,period.averages?.K,period.averages?.S,period.averages?.A,period.averages?.final,`V${period.criteriaVersion}`])}/></section>}
   {activeSections.includes('quality')&&<section className="panel report-section"><h2>Kualitas Data</h2><div className="report-summary-grid"><div><small>Record Pegawai</small><b>{value(selectedQuality.employeeCount)}</b></div><div><small>Ketidaksesuaian Rumus</small><b>{value(selectedQuality.reconciliation?.formulaMismatches)}</b></div><div><small>Temuan Aktif</small><b>{value(selectedQuality.reconciliation?.openFindings)}</b></div><div><small>Duplikasi Nama</small><b>{value(selectedQuality.uniqueness?.duplicateNameRecords)}</b></div></div><ReportTable headers={['Indikator','Nilai Valid','Kosong','Tidak Valid','Cakupan Valid','Batas Maksimum']} rows={indicatorRows}/></section>}
  </div>
  {role==='administrator'&&<section className="panel backup-panel">
   <div className="panel-head"><div><h2>Backup & Pemulihan Data</h2><p>Cadangan mencakup seluruh tabel dan record database, termasuk akun, riwayat, audit, serta data pegawai.</p></div><ShieldCheck size={20}/></div>
   <div className="backup-warning"><b>Cadangan berisi data sensitif.</b> Simpan file dengan aman. Pemulihan akan mengganti seluruh data saat ini dan tidak dapat dibatalkan.</div>
   <div className="backup-actions"><button type="button" className="btn secondary" disabled={downloadBackup.isPending} onClick={()=>{setBackupMessage('');downloadBackup.mutate()}}><ArrowDownToLine size={16}/>{downloadBackup.isPending?'Menyiapkan cadangan…':'Unduh Cadangan Database'}</button><label className="backup-file-label">Pilih file cadangan<input type="file" accept=".json,application/json" onChange={event=>{setBackupFile(event.target.files?.[0]||null);setConfirmation('');setBackupMessage('')}}/></label></div>
   {backupFile&&<div className="restore-confirm"><p><b>{backupFile.name}</b> · {numberFormat.format(backupFile.size/1024)} KB</p><label>Ketik <strong>PULIHKAN DATABASE</strong> untuk melanjutkan<input value={confirmation} onChange={event=>setConfirmation(event.target.value)} autoComplete="off"/></label><button type="button" className="btn danger" disabled={restore.isPending||confirmation!=='PULIHKAN DATABASE'} onClick={()=>restore.mutate()}><Upload size={16}/>{restore.isPending?'Memulihkan database…':'Pulihkan Database'}</button></div>}
   {(backupMessage||downloadBackup.error||restore.error)&&<div className={`alert ${downloadBackup.error||restore.error?'error':'success'}`} role={downloadBackup.error||restore.error?'alert':'status'}>{downloadBackup.error instanceof Error?downloadBackup.error.message:restore.error instanceof Error?restore.error.message:backupMessage}{!downloadBackup.error&&!restore.error&&backupMessage&&<CheckCircle2 size={16}/>}</div>}
  </section>}
 </div>;
}
