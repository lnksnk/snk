function isMobile (opts) {
    const mobileRE = /(android|bb\d+|meego).+mobile|armv7l|avantgo|bada\/|blackberry|blazer|compal|elaine|fennec|hiptop|iemobile|ip(hone|od)|iris|kindle|lge |maemo|midp|mmp|mobile.+firefox|netfront|opera m(ob|in)i|palm( os)?|phone|p(ixi|re)\/|plucker|pocket|psp|redmi|series[46]0|samsungbrowser.*mobile|symbian|treo|up\.(browser|link)|vodafone|wap|windows (ce|phone)|xda|xiino/i
    const notMobileRE = /CrOS/

    const tabletRE = /android|ipad|playbook|silk/i
    if (!opts) opts = {}
    let ua = opts.ua
    if (!ua && typeof navigator !== 'undefined') ua = navigator.userAgent
    if (ua && ua.headers && typeof ua.headers['user-agent'] === 'string') {
      ua = ua.headers['user-agent']
    }
    if (typeof ua !== 'string') return false
  
    let result =
      (mobileRE.test(ua) && !notMobileRE.test(ua)) ||
      (!!opts.tablet && tabletRE.test(ua))
  
    if (
        !result &&
        opts.tablet &&
        opts.featureDetect &&
        navigator &&
        navigator.maxTouchPoints > 1 &&
        ua.indexOf('Macintosh') !== -1 &&
        ua.indexOf('Safari') !== -1
    ) {
        result = true
    }
    if (!result && ua.toLowerCase().includes("mobile")) {
        result=true;
    }
    return result
}

function decodeHTMLEntities(text) {
    var entities = [
        ['amp', '&'],
        ['apos', '\''],
        ['#x27', '\''],
        ['#x2F', '/'],
        ['#39', '\''],
        ['#47', '/'],
        ['lt', '<'],
        ['gt', '>'],
        ['nbsp', ' '],
        ['quot', '"']
    ];

    for (var i = 0, max = entities.length; i < max; ++i)
        text = text.replace(new RegExp('&' + entities[i][0] + ';', 'g'), entities[i][1]);

    return text;
}

function convertHTMLEntity(text){
    const span = document.createElement('span');

    return text
    .replace(/&[#A-Za-z0-9]+;/gi, (entity,position,text)=> {
        span.innerHTML = entity;
        return span.innerText;
    });
}

function getAllUrlParams(url) {
    // get query string from url (optional) or window
    var queryString = url ? url.split('?')[1] : "";
    // we'll store the parameters here
    var obj = {};
    // if query string exists
    if (queryString) {
        // stuff after # is not part of query string, so get rid of it
        queryString = queryString.split('#')[0];
        // split our query string into its component parts
        var arr = queryString.split('&');
        for (var i = 0; i < arr.length; i++) {
            // separate the keys and the values
            var a = arr[i].split('=');
            // set parameter name and value (use 'true' if empty)
            var paramName = decodeURIComponent(a[0]);
            var paramValue = typeof (a[1]) === undefined ? "" : decodeURIComponent(a[1]);

            // if the paramName ends with square brackets, e.g. colors[] or colors[2]
            if (paramName.match(/\[(\d+)?\]$/)) {
                // create key if it doesn't exist
                var key = paramName.replace(/\[(\d+)?\]/, '');
                if (!obj[key]) obj[key] = [];
                // if it's an indexed array e.g. colors[2]
                if (paramName.match(/\[\d+\]$/)) {
                    // get the index value and add the entry at the appropriate position
                    var index = /\[(\d+)\]/.exec(paramName)[1];
                    obj[key][index] = paramValue;
                } else {
                    // otherwise add the value to the end of the array
                    obj[key].push(paramValue);
                }
            } else {
                // we're dealing with a string
                if (!obj[paramName]) {
                    // if it doesn't exist, create property
                    obj[paramName] = paramValue;
                } else if (obj[paramName] && typeof obj[paramName] === 'string'){
                    // if property does exist and it's a string, convert it to an array
                    obj[paramName] = [obj[paramName]];
                    obj[paramName].push(paramValue);
                } else {
                    // otherwise add the property
                    obj[paramName].push(paramValue);
                }
            }
        }
    }
    return obj;
}

var invalidinputfields={"button":true,"reset":true,"submit":true,"image":true};
function buildFormData(){
    var crntfrmdata=null;
    var frmargs=[];
    var captureFormVal=(nme,val)=>{
        if(crntfrmdata===null){
            crntfrmdata=new FormData();
        }
        if (val!==undefined&&val!==null&&typeof val==="object"&&Array.isArray(val)) {
            val.forEach((v)=>{
                crntfrmdata.append(nme,v);
            });
            return;
        }
        crntfrmdata.append(nme,val);
    }
    var captureInputElem=(inelm)=>{
        var inname=""
        if (inelm instanceof HTMLElement) {
            var inname="";
            if((inname=inelm.getAttribute("name")!==null&&inelm.getAttribute("name")!==""?inelm.getAttribute("name"):"")!==""){
                if (inelm instanceof HTMLInputElement) {
                    var type=inelm.getAttribute("type");
                    if (type===null) {
                        return
                    }
                    if (invalidinputfields[type]) {
                        return
                    } 
                    if (type==="file") {
                        if(inelm.files.length>0){
                            for(var fi=0;fi<inelm.files.length;fi++){
                                captureFormVal(inname,inelm.files[fi]);
                            }
                        }
                        return
                    }
                    var invalue=inelm.value;
                    if(invalue===null){
                        invalue="";
                    }
                    if (inelm.type==="radio"||inelm.type==="checkbox"){
                        if(inputelm.checked){
                            captureFormVal(inname,invalue); 
                        }
                        return
                    } else {
                        captureFormVal(inname,invalue);
                    }
                    return;
                }
                if (inelm instanceof HTMLSelectElement) {
                    var optns=inelm.options;
                    if(optns!==undefined&&optns!==null) {
                        for(var seli=optns.selectedIndex;seli<optns.length;seli++){
                            var optn=optns.item(seli);
                            if (optn!==null && optn.selected){
                                var optv=optn.getAttribute("value");
                                if(optv!==null) {
                                    captureFormVal(inname,optv)
                                }
                            }
                        }                            
                    }
                    return
                }
                if (inelm instanceof HTMLTextAreaElement) {
                    captureFormVal(inname,convertHTMLEntity(inelm.value))
                    return
                }
                var valattr=inelm.getAttribute("value");
                if (valattr!==null) {
                    captureFormVal(inname,valattr);
                }
            }
        }
    }
    Array.from(arguments).forEach((arg)=>{
        if(arg!==undefined&&arg!==null){
            if(typeof arg==="string"&&arg!==""){
                arg.trim().split(",").forEach((ar)=>{
                if((ar=ar.trim())!==""){
                    frmargs.push(ar);
                } 
                });
            } else if (arg instanceof HTMLElement){
                frmargs.push(arg);
            } else if (typeof arg==="object") {
                frmargs.push(arg);
            }
        }
    });
    frmargs.forEach((elm)=>{
        if(elm!==undefined&&elm!==null){
            if (typeof elm==="string" && elm!=="") {
                document.querySelectorAll(elm+" select").forEach((inputelm)=>{
                    captureInputElem(inputelm);
                });
                document.querySelectorAll(elm+" input").forEach((inputelm)=>{
                    captureInputElem(inputelm);
                });
                document.querySelectorAll(elm+" textarea").forEach((txtareaelm)=>{
                    captureInputElem(inputelm);
                });
            } else if (elm instanceof HTMLElement){
                if(elm instanceof HTMLInputElement || elm instanceof HTMLSelectElement || elm instanceof HTMLTextAreaElement) {
                    captureInputElem(elm);
                } else {
                    elm.querySelectorAll("select").forEach((inputelm)=>{
                        captureInputElem(inputelm);
                    });
                    elm.querySelectorAll("input").forEach((inputelm)=>{
                        captureInputElem(inputelm);
                    });
                    elm.querySelectorAll("textarea").forEach((txtareaelm)=>{
                        captureInputElem(txtareaelm);
                    });
                }
            } else if(typeof elm==="object"){
                var elmarr=[];
                if(Array.isArray(elm)){
                    elmarr.push(...elm);
                } else {
                    elmarr.push(elm);
                }
                elmarr.forEach((elme)=>{
                    if (elme!==undefined&&elme!==null&&typeof elme==="object"&&!Array.isArray(elme)){
                        Object.entries(elme).forEach((eelm)=>{
                            captureFormVal(eelm[0],eelm[1])
                        });
                    }
                })
            }
        }
    });
    if (crntfrmdata===undefined||crntfrmdata===null) {
        return emptyfrmdata;
    }
    return crntfrmdata;
}

var emptyfrmdata=new FormData();

function post(){
    var options=null;
    if(arguments.length===1){
        if(arguments[0]!==undefined&&arguments[0]!==null){
            if(typeof arguments[0]==="string" && arguments[0]!==""){
                options={"url":arguments[0]+""};
            } else if(typeof arguments[0]==="function") {
                var options=arguments[0]();
                if(typeof options==="string") {
                    options={"url":options+""};
                }
            } else if(typeof arguments[0] ==="object") {
                options={};
                Object.entries(arguments[0]).forEach((k,v)=>{
                    options[v]=k;
                });
            }
        }
    }
}

function parse(options){
    var startParsing=options["start"]!==undefined&&options["start"]!==null&&typeof options["start"] === "function"?options["start"]:function(){};
    var doneParsing=options["end"]!==undefined&&options["end"]!==null&&typeof options["end"] === "function"?options["end"]:function(){};
    var print=options["print"]!==undefined&&options["print"]!==null&&typeof options["print"] === "function"?options["print"]:function(){};
    var write=options["write"]!==undefined&&options["write"]!==null&&typeof options["write"] === "function"?options["write"]:function(){};
    var evalactive=options["eval"]!==undefined&&options["eval"]!==null&&typeof options["eval"] === "function"?options["eval"]:function(){};
    var prepostlbl={"pre":options["prelbl"]!==undefined&&options["prelbl"]!==null&&typeof options["prelbl"] === "string"?options["prelbl"]:"<@",
                    "post":options["postlbl"]!==undefined&&options["postlbl"]!==null&&typeof options["postlbl"] === "string"?options["postlbl"]:"@>"};
    var unparsedcontents=options["template"]!==undefined&&options["template"]!==null&&typeof options["template"] === "string"?[options["template"]]:options["template"]!==undefined&&options["template"]!==null&&typeof options["template"] === "function"?options["template"]():options["template"]!==undefined&&options["template"]!==null?options["template"]:[];
    var activecode="";
    function doParser(){
        var mxprel=prepostlbl["pre"].length;
        var mxpostl=prepostlbl["post"].length;
        var isatvlvl=false;

        function capturePrint(capcontent){
            var endatv=activecode.trimEnd();
            if (endatv.length>0){
                if (["(","[","+","=",","].includes(endatv.substring(endatv.length-1))){
                    activecode+=`\`${capcontent}\``;
                } else {
                    activecode+=`print(\`${capcontent}\`);`;
                }
            } else {
                activecode+=`print(\`${capcontent}\`);`;
            }
        }
        for(var i=0;i<arguments.length;i++){
            var args=arguments[i]+"";
            var argsl=args.length;
            var lstpren=-1;
            var lsttargetn=-1;
            var lstpostn=-1;
            
            while(args.length>0) {
                if(isatvlvl){
                    if((lstpostn=args.indexOf(prepostlbl["post"]))>-1){
                        isatvlvl=false;
                        var postarg=args.substring(0,lstpostn);
                        if(postarg!==""){
                            if(postarg.includes("[#target:")){
                                while((lsttargetn=postarg.indexOf("[#target:"))>-1){
                                    if (postarg.substring(lsttargetn+"[#target:".length).indexOf("#]")>0){
                                        activecode+=postarg.substring(0,lsttargetn);
                                        postarg=postarg.substring(lsttargetn+"[#target:".length);
                                        activecode+=`_target(${postarg.substring(0,postarg.indexOf("#]"))})`;
                                        postarg=postarg.substring(postarg.indexOf("#]")+"#]".length);
                                    } else {
                                        break
                                    }
                                }
                                if (postarg!==""){
                                    activecode+=postarg;
                                }
                            } else {
                                activecode+=postarg;
                            }
                        }
                        args=args.substring(lstpostn+mxpostl);
                        continue;
                    }
                } else {
                    if((lstpren=args.indexOf(prepostlbl["pre"]))>-1){
                        isatvlvl=true;
                        var prearg=args.substring(0,lstpren);
                        if (prearg!==""){
                            if(activecode===""){
                                print(prearg);
                            } else {
                                //activecode+=`print(\`${prearg}\`);`;
                                capturePrint(prearg);
                            }
                        }
                        args=args.substring(lstpren+mxprel);
                    } else {
                        var psvarg=args;
                        if(activecode===""){
                            print(psvarg);
                        } else {
                            capturePrint(psvarg);
                        }
                        break;
                    }
                }
            }
        }
    }

    if (Array.isArray(unparsedcontents) && unparsedcontents.length>0) {
        activecode="";
        startParsing();
        unparsedcontents.forEach((unparsed)=>{
            doParser(unparsed)
        });
        if(activecode!==""){
            evalactive(activecode);
        }
        doneParsing();
    }
}

function elemAttributes(elm,elmattrs){
    if(typeof elmattrs ==="string") {
        elmattrs=elmattrs.trim();
        while(elmattrs!=""){
            var attrnme="";
            if(elmattrs.indexOf("=")>0){
                attrnme=elmattrs.substring(0,elmattrs.indexOf("=")).trim();
                if(attrnme.startsWith(`"`)&&elmattrs.endsWith(`"`)){
                    attrnme=attrnme.substring(1,attrnme.length-1);
                } else if(attrnme.startsWith(`'`)&&attrnme.endsWith(`'`)){
                    attrnme=attrnme.substring(1,attrnme.length-1);
                }
                elmattrs=elmattrs.substring(elmattrs.indexOf("=")+1).trim();
                if (attrnme!==""&&elmattrs!==""){
                    var txtpar=elmattrs.substring(0,1);
                    var attrval="";
                    if (txtpar===`"`||txtpar===`'`){
                        if((elmattrs=elmattrs.substring(1).trim()).indexOf(txtpar)>-1){
                            attrval=elmattrs.substring(0,elmattrs.indexOf(txtpar));
                            elmattrs=elmattrs.substring(elmattrs.indexOf(txtpar)+txtpar.length).trim();
                            if(attrval!=""){
                                elm.setAttribute(attrnme,attrval);
                            } else {
                                break;
                            }
                        } else {
                            break;
                        }
                    } else if((attrval=elmattrs.substring(0,elmattrs.indexOf(" ")>0?elmattrs.indexOf(" "):elmattrs.length).trim())!=="") {
                        elm.setAttribute(attrnme,attrval);
                        if (elmattrs.indexOf(" ")>0){
                            elmattrs=elmattrs.substring(elmattrs.indexOf(" ")+1).trim();
                        } else {
                            break;
                        }
                    } else {
                        break;
                    }
                } else {
                    break;
                }
            } else {
                break;
            }
        }
    }
}

var sleepSync = (ms) => {
    const end = new Date().getTime() + ms;
    while (new Date().getTime() < end) { /* do nothing */ }
  }

function snkEval(){
    if (arguments.length>0) {
       for(var i=0;i<arguments.length;i++){
            var arg=arguments[i];
            if(arg!==undefined&&arg!==null){
                if (arg instanceof HTMLElement){
                    _snkEval(arg);
                } else if(typeof arg ==="object" && !Array.isArray(arg)) {
                    _snkEval(arg);
                }
            }
       }
    } else {
        _snkEval();
    }
}

function prepTargetContent(targetelem, cntnttoprep){
    if (cntnttoprep===undefined||cntnttoprep===null||(cntnttoprep+"").length===0){
        return;
    }
    if (targetelem!==undefined && targetelem!==null && typeof targetelem ==="function"){
        targetelem(cntnttoprep);
        return
    }
    if (targetelem!==undefined && targetelem!==null && typeof targetelem ==="string"){
        if (targetelem===""){
            return
        }
        var trgtsfound=document.querySelectorAll(targetelem);
        if (trgtsfound.length>0) {
            trgtsfound.forEach((trgtelm)=>{
                prepTargetContent(trgtelm,cntnttoprep);
            });
            return
        }
        return
    }
    if (targetelem instanceof HTMLElement) {        
        prepElementInnerHtml(targetelem,cntnttoprep);
        return
    }
    return targetelem;
}

function prepElementInnerHtml(targetelem,htmlcontent) {
    if (targetelem instanceof HTMLElement) {
        if (htmlcontent!==undefined&&htmlcontent!==null&&typeof htmlcontent ==="string" && (htmlcontent=htmlcontent.trim())!=="") {
            targetelem.innerHTML=htmlcontent;
        }
        targetelem.querySelectorAll("script").forEach((elm)=>{
            if (elm instanceof HTMLScriptElement) {
                var script=elm.innerHTML;
                var atti=0;
                var attl=elm.attributes.length;
                var scrptelm=document.createElement("script");
                while(atti<attl) {
                    var attr=elm.attributes.item(atti++);
                    scrptelm.setAttribute(attr.name,attr.value);
                }
                if(script!==undefined&&script!==null) {
                    scrptelm.innerHTML=script;   
                }
                elm.parentNode.replaceChild(scrptelm,elm);
            }
        })
    }
}

function _snkEval(){
    var settings={};
    if (arguments.length==1&&arguments[0]!==undefined&&arguments[0]!==null) {
        if (arguments[0] instanceof HTMLElement){
            if(arguments[0].attributes.length>0){
                for(var attri=0;attri<arguments[0].attributes.length;attri++){
                    var attr=arguments[0].attributes[attri];
                    if(attr.name==="target"||attr.name=="post"||attr.name==="url"||attr.name==="json"||attr.name=="source") {
                        settings[attr.name]=attr.value;
                    }
                }
            }
        } else if(typeof arguments[0] === "object" && !Array.isArray(arguments[0])) {
            Object.entries(arguments[0]).forEach((entry)=>{
                if(entry[0]==="target"||entry[0]==="post"||entry[0]==="url"||entry[0]==="json"||entry[0]==="headers"||entry[0]==="source") {
                    settings[entry[0]]=entry[1];
                }
            });
        }
    }
    var sourceElm=settings["source"]!==undefined&&settings["source"]!==null?settings["source"]:document.currentScript;
    if (typeof sourceElm === "string") {
        sourceElm=document.querySelector(sourceElm);
    }
    var target=settings["target"]!==undefined&&settings["target"]!==null?settings["target"]:sourceElm!==null?sourceElm.getAttribute("target"):"";
    if(target===null){
        target="";
    }
    var jsonref=settings["json"]!==undefined&&settings["json"]!==null?settings["json"]:sourceElm!==null?sourceElm.getAttribute("json"):null;
    if (jsonref!==undefined&&jsonref!==null&&typeof jsonref==="object") {
        jsonref=JSON.stringify(jsonref);
    }
    var headers=settings["headers"]!==undefined&&settings["headers"]!==null?settings["headers"]:sourceElm!==null?sourceElm.getAttribute("headers"):null;
    if (headers!==undefined&&headers!==null&&typeof headers==="object") {
        headers=JSON.stringify(headers);
    }
    var formsrefs=settings["post"]!==undefined&&settings["post"]!==null?settings["post"]:sourceElm!==null?sourceElm.getAttribute("post"):"";
    if (formsrefs!==undefined&&formsrefs!==null){
        if (formsrefs instanceof HTMLElement) {
            formsrefs=[formsrefs];
        } else if(typeof formsrefs ==="string") {
            formsrefs=formsrefs.split(",");
        } else {
            formsrefs=[formsrefs];
        }
    } else {
        formsrefs=[];
    }
    var urlref=settings["url"]!==undefined&&settings["url"]!==null?settings["url"]:sourceElm!==null?sourceElm.getAttribute("url"):null;
    if(urlref!==null){
        if(typeof urlref ==="string" && (urlref=urlref.trim())!=="") {
            urlref=[urlref];
        } else if(typeof urlref==="function" && ((urlref=urlref())!==undefined&&urlref!==null)){
            url=(typeof urlref ==="string"&&(urlref=urlref.trim())!=="")?[urlref]:(typeof urlref ==="object" && Array.isArray(urlref))?urlref:[];
        } else {
            urlref=[];
        }
    } else {
        urlref=[];
    }
    if(urlref.length>0) {
        var frmdata=buildFormData(...formsrefs);
        for(let urlrf of urlref) {
            var doclocation=document.location.href;
            var doclocationroot=doclocation;
            if(doclocation.lastIndexOf("://")<doclocation.lastIndexOf("/")-"://".length){
                doclocationroot=doclocation.substring(doclocation.lastIndexOf("://")+"://".length);
                doclocationroot=doclocation.substring(0,doclocation.lastIndexOf("://")+"://".length)+doclocationroot.substring(0,doclocationroot.indexOf("/"));
                if(!doclocation.endsWith("/")){
                    doclocation+="/"
                } else {
                    doclocation=doclocation.substring(0,doclocation.lastIndexOf("/")+1);
                }
            }
            if(urlrf.indexOf("/")==-1){
                urlrf=doclocation+urlrf;
            } else {
                urlrf=doclocationroot+urlrf;
            }
            var xhttp = new XMLHttpRequest();
            xhttp.onreadystatechange = function() {
                if ((xhttp.readyState === XMLHttpRequest.DONE) && (this.status==0 || this.status == 200)) {
                    prepTargetContent(target,this.responseText&&this.responseText!==null?this.responseText:"");
                }
            };
            xhttp.onerror==function(){
                
            };
            if (typeof urlrf==="string") {
                if (urlrf.lastIndexOf("?")>-1) {
                    
                    var urls=urlrf.substring(urlrf.lastIndexOf("?")+1).split("&")
                    urlrf=urlrf.substring(0,urlrf.lastIndexOf("?")+1);
                    urls.forEach((urf,uri)=>{
                        if (urf.indexOf("=")>0){
                            urf=encodeURIComponent(urf.substring(0,urf.indexOf("=")))+"="+encodeURIComponent(urf.substring(urf.indexOf("=")+1));
                        } else {
                            urf=encodeURIComponent(urf);
                        }
                        urlrf+=urf+(uri<urls.length-1?"&":"");
                    });
                }
            }
            if (typeof urlrf ==="string") {
                if (urlrf.lastIndexOf("?")>-1) {
                    urlrf+="&"+uniqueId("");
                } else {
                    urlrf+="?"+uniqueId("");
                }
            }
            if (jsonref!==null) {
                if (jsonref instanceof HTMLInputElement || jsonref instanceof HTMLTextAreaElement) {
                    jsonref=jsonref.value;
                } else if (typeof jsonref==="object" || Array.isArray(jsonref)) {
                    jsonref=JSON.stringify(jsonref);
                } else if (typeof jsonref==="function") {
                    jsonref=jsonref();
                } else if (typeof jsonref!=="string"){
                    jsonref=null;
                }
            }
            if(headers===undefined||headers===null) {
                try {
                    GlobalUniqueID=sse.session();
                } catch (e){}
                headers={"Cache-Control": "no-cache, no-store, max-age=0","Pragma":"no-cache","Global-Uid":GlobalUniqueID};
            }
            if(frmdata!==null||jsonref!==null) {
                xhttp.open("POST",urlrf,true);
                if(headers!==undefined&&headers!==null&&typeof headers==="object"&&!Array.isArray(headers)) {
                    for(h in headers) {
                        xhttp.setRequestHeader(h,headers[h]);
                    }
                }
                if (jsonref!==null){
                    xhttp.setRequestHeader("Content-Type", "application/json; charset=UTF-8");
                    xhttp.send(jsonref);
                } else if (frmdata!==null){
                    xhttp.send(frmdata);
                }
            } else {
                xhttp.open("GET",urlrf,true);
                if(headers!==undefined&&headers!==null&&typeof headers==="object"&&!Array.isArray(headers)) {
                    for(h in headers) {
                        xhttp.setRequestHeader(h,headers[h]);
                    }
                }
                xhttp.send();
            }
        }
    }
}

function processContent(template) {
    var conttentprepped=""
    
    if (template!==undefined&&template!==null) {
        conttentprepped=Array.isArray(template)?template.join(""):template;
    }
    function extract(cntntprpd) {
        var trgtprelbl="[#:";
        var trgtpostlbl=":#]";
        var trgti=-1
        var precntnt="";
        var trgtlbl="";
        var trgtcntnt="";
        while(cntntprpd.length>0){
            if((trgti=cntntprpd.indexOf(trgtprelbl))>-1){
                precntnt+=cntntprpd.substring(0,trgti);
                cntntprpd=cntntprpd.substring(trgti+trgtprelbl.length);
                if((trgti=cntntprpd.indexOf(trgtpostlbl))>-1){
                    trgtlbl=cntntprpd.substring(0,trgti);
                    cntntprpd=cntntprpd.substring(trgti+trgtpostlbl.length);
                    if (trgtlbl!==""){
                        if ((trgti=cntntprpd.indexOf(trgtprelbl+trgtlbl+trgtpostlbl))>-1){
                            trgtcntnt=cntntprpd.substring(0,trgti);
                            cntntprpd=cntntprpd.substring(trgti+(trgtprelbl+trgtlbl+trgtpostlbl).length)
                            var trgtsfnd=document.querySelectorAll(trgtlbl);
                            if (trgtsfnd.length>0){
                                trgtsfnd.forEach((dstelm)=>{
                                    prepTargetContent(dstelm,trgtcntnt);
                                });
                            } else {
                                precntnt+=(trgtprelbl+trgtlbl+trgtpostlbl);
                            }
                        } else {
                            precntnt+=trgtlbl
                        }
                    }
                } else {
                    precntnt+=cntntprpd=cntntprpd.substring(0,trgti+trgtpostlbl.length);
                    cntntprpd=cntntprpd.substring(trgti+trgtpostlbl.length);
                }
            } else {
                break
            }
        }
        return precntnt+cntntprpd;
    }
    if ((conttentprepped=extract(conttentprepped)).length>0){
        return conttentprepped
    } else {
        return "";
    }
}

function uniqueId(prefix){
    return `${prefix}${new Date().getTime()}`;
}

var GlobalUniqueID=uniqueId("UID");