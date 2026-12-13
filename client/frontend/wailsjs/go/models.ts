export namespace apiclient {
	
	export class CertInfo {
	    subject: string;
	    // Go type: time
	    not_after: any;
	    fingerprint: string;
	
	    static createFrom(source: any = {}) {
	        return new CertInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.subject = source["subject"];
	        this.not_after = this.convertValues(source["not_after"], null);
	        this.fingerprint = source["fingerprint"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Me {
	    login: string;
	    // Go type: time
	    ultimo_login?: any;
	    sessao_expira_dias_sem_uso: number;
	
	    static createFrom(source: any = {}) {
	        return new Me(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.login = source["login"];
	        this.ultimo_login = this.convertValues(source["ultimo_login"], null);
	        this.sessao_expira_dias_sem_uso = source["sessao_expira_dias_sem_uso"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class Planilha {
	    nome: string;
	    tamanho: number;
	    base64: string;
	
	    static createFrom(source: any = {}) {
	        return new Planilha(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nome = source["nome"];
	        this.tamanho = source["tamanho"];
	        this.base64 = source["base64"];
	    }
	}
	export class Servidor {
	    ok: boolean;
	    latency_ms: number;
	    versao: string;
	    erro?: string;
	    cod_erro?: string;
	
	    static createFrom(source: any = {}) {
	        return new Servidor(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.latency_ms = source["latency_ms"];
	        this.versao = source["versao"];
	        this.erro = source["erro"];
	        this.cod_erro = source["cod_erro"];
	    }
	}
	export class Status {
	    api_url: string;
	    dispositivo: string;
	    usuario: string;
	    ultima_tela: string;
	    certificado?: apiclient.CertInfo;
	    cert_erro?: string;
	    servidor: Servidor;
	    token_salvo: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.api_url = source["api_url"];
	        this.dispositivo = source["dispositivo"];
	        this.usuario = source["usuario"];
	        this.ultima_tela = source["ultima_tela"];
	        this.certificado = this.convertValues(source["certificado"], apiclient.CertInfo);
	        this.cert_erro = source["cert_erro"];
	        this.servidor = this.convertValues(source["servidor"], Servidor);
	        this.token_salvo = source["token_salvo"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

