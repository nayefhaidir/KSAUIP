import React from 'react';
import ReactDOM from 'react-dom/client';
import { MutationCache, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { BrowserRouter } from 'react-router-dom';
import App from './App';
import { showToast } from './notifications';
import './styles.css';
const queryClient=new QueryClient({
  mutationCache:new MutationCache({
    onSuccess:(_data,_variables,_context,mutation)=>{
      void queryClient.invalidateQueries();
      const meta=mutation.options.meta;
      if(meta?.silentToast!==true)showToast(typeof meta?.successMessage==='string'?meta.successMessage:'Proses berhasil.');
    },
    onError:(error,_variables,_context,mutation)=>{
      const meta=mutation.options.meta;
      if(meta?.silentToast!==true)showToast(error instanceof Error?error.message:'Tindakan gagal.','error');
    },
  }),
  defaultOptions:{queries:{staleTime:30_000,retry:1}},
});
ReactDOM.createRoot(document.getElementById('root')!).render(<React.StrictMode><QueryClientProvider client={queryClient}><BrowserRouter><App/></BrowserRouter></QueryClientProvider></React.StrictMode>);
