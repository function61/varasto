import FileImage from 'bootstrap-icons/icons/file-image.svg';
import FileMusic from 'bootstrap-icons/icons/file-music.svg';
import FilePlay from 'bootstrap-icons/icons/file-play.svg';
import FileZip from 'bootstrap-icons/icons/file-zip.svg';
import File_ from 'bootstrap-icons/icons/file.svg';
import FiletypeDoc from 'bootstrap-icons/icons/filetype-doc.svg';
import FiletypePdf from 'bootstrap-icons/icons/filetype-pdf.svg';
import FiletypePpt from 'bootstrap-icons/icons/filetype-ppt.svg';
import FiletypeXls from 'bootstrap-icons/icons/filetype-xls.svg';
import { unrecognizedValue } from 'f61ui/utils';
import { File } from 'generated/stoserver/stoservertypes_types';
import * as React from 'react';

export enum Filetype {
	Word,
	Excel,
	Powerpoint,
	Spreadsheet,
	Picture,
	Video,
	Pdf,
	Audio,
	Archive,
	Other,
}

export function iconForFiletype(cl: Filetype): React.ReactNode {
	switch (cl) {
		case Filetype.Word:
			return <FiletypeDoc />;
		case Filetype.Excel:
			return <FiletypeXls />;
		case Filetype.Powerpoint:
			return <FiletypePpt />;
		case Filetype.Spreadsheet:
			return <FiletypeXls />;
		case Filetype.Picture:
			return <FileImage />;
		case Filetype.Video:
			return <FilePlay />;
		case Filetype.Pdf:
			return <FiletypePdf />;
		case Filetype.Audio:
			return <FileMusic />;
		case Filetype.Archive:
			return <FileZip />;
		case Filetype.Other:
			return <File_ />;
		default:
			throw unrecognizedValue(cl);
	}
}

export function filetypeForFile(file: File): Filetype {
	const ext = /\.([^.]+)$/.exec(file.Path);
	if (!ext) {
		return Filetype.Other;
	}

	switch (ext[1].toLowerCase()) {
		case 'doc':
		case 'docx':
			return Filetype.Word;
		case 'xls':
		case 'xlsx':
			return Filetype.Excel;
		case 'ppt':
		case 'pptx':
			return Filetype.Powerpoint;
		case 'ods':
			return Filetype.Spreadsheet;
		case 'jpg':
		case 'jpeg':
		case 'gif':
		case 'png':
		case 'bmp':
			return Filetype.Picture;
		case 'avi':
		case 'divx':
		case 'mp4':
		case 'mkv':
		case 'mov':
		case 'flv':
		case 'wmv':
		case '3gp':
		case 'webm':
			return Filetype.Video;
		case 'pdf':
			return Filetype.Pdf;
		case 'mp3':
		case 'wav':
		case 'mid':
		case 'flac':
		case 'ogg':
			return Filetype.Audio;
		case 'zip':
		case 'gz':
		case 'tar':
		case '7z':
			return Filetype.Archive;
		default:
			return Filetype.Other;
	}
}
