export namespace main {
	
	export class Config {
	    server: string;
	    nickname: string;
	    password: string;
	    saveDir: string;
	
	    static createFrom(source: any = {}) {
	        return new Config(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.server = source["server"];
	        this.nickname = source["nickname"];
	        this.password = source["password"];
	        this.saveDir = source["saveDir"];
	    }
	}

}

