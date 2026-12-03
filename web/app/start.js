const renderSOPCatalogBase=renderSOPCatalog;
renderSOPCatalog=function(){renderSOPCatalogBase();const success=document.querySelector('.overview-metric.success span');if(success)success.textContent='成功完成的运行';const successSmall=document.querySelector('.overview-metric.success small');if(successSmall)successSmall.textContent='累计成功次数'};
boot().catch(e=>{finishBootLoader();document.body.innerHTML=`<main style="padding:30px"><p>启动失败：${escapeHTML(e.message)}</p><p><a href="${escapeHTML(location.pathname+location.search+location.hash)}">重试</a></p></main>`});
