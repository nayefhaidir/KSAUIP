import {afterEach,beforeEach,describe,expect,it,vi} from 'vitest';
import {fireEvent,render,screen,waitFor} from '@testing-library/react';
import {QueryClient,QueryClientProvider} from '@tanstack/react-query';
import Reports from './Reports';

const employee={
 id:1,sourceId:'test',no:1,name:'Pegawai Contoh',nip:'123456789',position:'Analis',education:'S1',
 assessmentAttended:true,assessmentDate:'2025-01-15',assessment:'I',performanceRatings:['A','B'],
 certificationItems:['Sertifikasi A'],certifications:'Sertifikasi A',certStatus:'Aktif',certEligibleCount:1,
 note:'',indicators:{learningEligible:75,roleRange:80,professionCount:70,assessment:90,performance:137.5,certificationEligible:85,attendance:100,disciplinary:100},
 K:75,S:104.17,A:100,final:86.67,classification:'I',scoringComplete:true,
};

describe('reports',()=>{
 beforeEach(()=>{
  const responses:Record<string,unknown>={
   '/dashboard/overview':{totalEmployees:1,scoredEmployees:1,averageFinalScore:86.67,classification:{I:1,II:0,III:0},indicators:{K:75,S:104.17,A:100}},
   '/employees?page=1&limit=200&sort=name_asc':{data:[employee],total:1,page:1,limit:200},
   '/assessment-periods':{data:[]},
   '/data-quality/summary':{employeeCount:1,reconciliation:{formulaMismatches:0,openFindings:0},uniqueness:{duplicateNameRecords:0},indicators:[]},
  };
  vi.stubGlobal('fetch',vi.fn(async(input:RequestInfo|URL)=>({
   ok:true,
   json:async()=>responses[String(input).replace('/api/v1','')]||{},
  })));
 });
 afterEach(()=>vi.unstubAllGlobals());

 it('renders the complete report and supports selecting custom sections',async()=>{
  const client=new QueryClient({defaultOptions:{queries:{retry:false}}});
  const {container}=render(<QueryClientProvider client={client}><Reports role="viewer"/></QueryClientProvider>);
  expect((await screen.findAllByText('Pegawai Contoh')).length).toBeGreaterThan(1);
  expect(container.querySelectorAll('.report-sheet .report-section')).toHaveLength(6);
  expect(screen.queryByRole('heading',{name:'Backup & Pemulihan Data'})).not.toBeInTheDocument();

  fireEvent.click(screen.getByRole('button',{name:'Laporan Custom'}));
  for(const label of ['Ringkasan KSA','Nilai KSA seluruh pegawai','Rincian delapan indikator','Data pendukung pegawai','Kualitas data']){
   fireEvent.click(screen.getByLabelText(label));
  }
  await waitFor(()=>expect(container.querySelectorAll('.report-sheet .report-section')).toHaveLength(1));
  expect(container.querySelector('.report-sheet .report-section h2')).toHaveTextContent('Riwayat Periode');
 });
});
