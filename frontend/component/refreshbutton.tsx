import ArrowClockwise from 'bootstrap-icons/icons/arrow-clockwise.svg';
import * as React from 'react';

interface RefreshButtonProps {
	refresh: () => void;
}

export class RefreshButton extends React.Component<RefreshButtonProps, {}> {
	render() {
		return (
			<a onClick={this.props.refresh} style={{ cursor: 'pointer' }} title="Refresh">
				<ArrowClockwise />
			</a>
		);
	}
}
