export namespace main {
	
	export class AppPreferences {
	    preferredDelimiter: string;
	    preferredEncoding: string;
	    lastOpenDirectory: string;
	    windowWidth: number;
	    windowHeight: number;
	    showFileInspector: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppPreferences(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.preferredDelimiter = source["preferredDelimiter"];
	        this.preferredEncoding = source["preferredEncoding"];
	        this.lastOpenDirectory = source["lastOpenDirectory"];
	        this.windowWidth = source["windowWidth"];
	        this.windowHeight = source["windowHeight"];
	        this.showFileInspector = source["showFileInspector"];
	    }
	}
	export class AppReleaseInfo {
	    version: string;
	    commit: string;
	    releaseURL: string;
	    isDev: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppReleaseInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.commit = source["commit"];
	        this.releaseURL = source["releaseURL"];
	        this.isDev = source["isDev"];
	    }
	}
	export class AppUpdateInfo {
	    checked: boolean;
	    currentVersion: string;
	    latestVersion: string;
	    releaseURL: string;
	    publishedAt: string;
	    available: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new AppUpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.checked = source["checked"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.releaseURL = source["releaseURL"];
	        this.publishedAt = source["publishedAt"];
	        this.available = source["available"];
	        this.error = source["error"];
	    }
	}
	export class CurrentFileInfo {
	    path: string;
	    name: string;
	    loaded: boolean;
	    readOnly: boolean;
	    generatedHeaders: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CurrentFileInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.loaded = source["loaded"];
	        this.readOnly = source["readOnly"];
	        this.generatedHeaders = source["generatedHeaders"];
	    }
	}
	export class DiagnosticsInfo {
	    logPath: string;
	    logDir: string;
	    privacyNotice: string;
	
	    static createFrom(source: any = {}) {
	        return new DiagnosticsInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.logPath = source["logPath"];
	        this.logDir = source["logDir"];
	        this.privacyNotice = source["privacyNotice"];
	    }
	}
	export class FileConflictState {
	    changed: boolean;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new FileConflictState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.changed = source["changed"];
	        this.message = source["message"];
	    }
	}
	export class FileInspectorInfo {
	    path: string;
	    name: string;
	    format: string;
	    delimiter: string;
	    encoding: string;
	    activeSheet: string;
	    rowCount: number;
	    columnCount: number;
	    readOnly: boolean;
	    sizeBytes: number;
	
	    static createFrom(source: any = {}) {
	        return new FileInspectorInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.format = source["format"];
	        this.delimiter = source["delimiter"];
	        this.encoding = source["encoding"];
	        this.activeSheet = source["activeSheet"];
	        this.rowCount = source["rowCount"];
	        this.columnCount = source["columnCount"];
	        this.readOnly = source["readOnly"];
	        this.sizeBytes = source["sizeBytes"];
	    }
	}
	export class ImportOptions {
	    delimiter: string;
	    customDelimiter: string;
	    encoding: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.delimiter = source["delimiter"];
	        this.customDelimiter = source["customDelimiter"];
	        this.encoding = source["encoding"];
	    }
	}
	export class ImportPreview {
	    path: string;
	    format: string;
	    rows: string[][];
	    detectedDelimiter: string;
	    selectedDelimiter: string;
	    detectedEncoding: string;
	    selectedEncoding: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.format = source["format"];
	        this.rows = source["rows"];
	        this.detectedDelimiter = source["detectedDelimiter"];
	        this.selectedDelimiter = source["selectedDelimiter"];
	        this.detectedEncoding = source["detectedEncoding"];
	        this.selectedEncoding = source["selectedEncoding"];
	    }
	}
	export class PageData {
	    revision: number;
	    start: number;
	    headers: string[];
	    data: string[][];
	    totalRows: number;
	    columnCount: number;
	
	    static createFrom(source: any = {}) {
	        return new PageData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.start = source["start"];
	        this.headers = source["headers"];
	        this.data = source["data"];
	        this.totalRows = source["totalRows"];
	        this.columnCount = source["columnCount"];
	    }
	}
	export class RecentFile {
	    path: string;
	    name: string;
	
	    static createFrom(source: any = {}) {
	        return new RecentFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	    }
	}
	export class SaveData {
	    revision: number;
	    rowOrigins: number[];
	    columnOrigins: number[];
	    data: string[][];
	    deletedRows: number[];
	
	    static createFrom(source: any = {}) {
	        return new SaveData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.rowOrigins = source["rowOrigins"];
	        this.columnOrigins = source["columnOrigins"];
	        this.data = source["data"];
	        this.deletedRows = source["deletedRows"];
	    }
	}
	export class SheetInfo {
	    enabled: boolean;
	    current: string;
	    sheets: string[];
	
	    static createFrom(source: any = {}) {
	        return new SheetInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.current = source["current"];
	        this.sheets = source["sheets"];
	    }
	}

}

